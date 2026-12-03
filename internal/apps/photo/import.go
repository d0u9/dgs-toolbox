package photo

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"

	"dgs-toolbox/internal/apps/photo/importer"
	"dgs-toolbox/internal/apps/photo/photofile"
	"dgs-toolbox/internal/apps/photo/postprocess"
	"dgs-toolbox/internal/apps/photo/skipdirs"
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/tui"
	"dgs-toolbox/internal/tui/confirm"
	"dgs-toolbox/internal/tui/contextmenu"
	"dgs-toolbox/internal/tui/datafield"
	"dgs-toolbox/internal/tui/fieldset"
	"dgs-toolbox/internal/tui/fileexplorer"
	"dgs-toolbox/internal/tui/form"
	"dgs-toolbox/internal/tui/overlay"
	"dgs-toolbox/internal/tui/pageactions"
	"dgs-toolbox/internal/tui/scrolllist"
	"dgs-toolbox/internal/tui/stepper"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	sourceField = iota
	destinationField
	pathFieldCount
)

const (
	sourceID      = "source"
	destinationID = "destination"
	operationID   = "operation"
	incrementalID = "incremental"
	extensionsID  = "extensions"
	duplicatesID  = "duplicates"
	parallelID    = "parallelism"
	deleteStateID = "delete-state"
	checkRenameID = "check-rename"
	rangeID       = "range"
)

var (
	parameterIDs = []string{operationID, incrementalID, extensionsID, rangeID, duplicatesID, parallelID, checkRenameID}
)

const (
	postprocessOrganize = "Organize by capture date"
)

type importStage int

const (
	setupStage importStage = iota
	scanStage
	parameterStage
	processingStage
	postprocessStage
	resultStage
)

type scannedFile struct {
	side       string
	path       string
	size       int64
	mediaKind  mediaKind
	hasSidecar bool
}

type mediaKind int

const (
	mediaOther mediaKind = iota
	mediaJPEG
	mediaRAW
)

type scanSummary struct {
	source      []scannedFile
	destination []scannedFile
	// sourceErrors are entries of Source that could not be read. Any of them
	// means the inventory is incomplete, and Processing refuses to start: a
	// Result reporting every scanned file verified must not be read as every
	// file on the card.
	sourceErrors []string
	// sourceSkipped are Source entries deliberately left out: symbolic links,
	// special files, and hidden system folders that cannot be read.
	sourceSkipped []string
	// destinationErrors block incremental Processing: absence cannot be proved
	// from an incomplete destination inventory.
	destinationErrors  []string
	destinationSkipped []string
	// destinationMissing is a Destination that does not exist: Processing
	// creates it. It is shown, because the empty mount point of an unmounted
	// disk looks the same and would receive the photos on the local disk.
	destinationMissing bool
	// days are each Source shot's capture day, by pairKey, for Range.
	days map[string]string
}

type importPlan struct {
	eligible   int
	duplicates int
	skipped    int
	processed  int
	operation  string
	checks     int
	// incremental plans decide copies only after content checks, so processed
	// and skipped are not known in advance.
	incremental bool
}

type scanTickMsg time.Time
type scanDoneMsg struct {
	generation int
	summary    scanSummary
	targets    []scanSummary
}

type transferEventMsg importer.Event
type transferDoneMsg importer.Result
type postprocessProgressMsg postprocess.Progress
type postprocessPulseMsg struct{}

type postprocessPlannedMsg struct {
	plan     postprocess.Plan
	existing []string
}
type postprocessDoneMsg struct {
	result     postprocess.Result
	stateError error
}

type workerPhase int

const (
	workerIdle workerPhase = iota
	workerChecking
	workerCheckingDestination
	workerCopying
	workerVerifying
	workerPublishing
	workerDone
)

type processingWorker struct {
	event           importer.Event
	number          int
	jobIndex        int
	file            scannedFile
	phase           workerPhase
	progress        int
	sourceHash      string
	destinationHash string
}

type processingState struct {
	files      []scannedFile
	verified   []scannedFile
	results    []importer.FileResult
	failed     int
	sourceKept int
	skipped    int
	existing   int
	// conflicts are incremental Skips: the name holds different content, so
	// the photo was not imported. They are counted apart from other skips.
	conflicts int
	// earlierKept counts source-kept Moves of earlier batches still recorded
	// in the state file, which deleting it would forget.
	earlierKept int
	// inventory is how many destination files the incremental inventory has
	// listed; it moves before any worker does.
	inventory int
	// moving marks a multi-target Move; decided counts sources whose overall
	// outcome is known, which after the copies is the source-removal check.
	moving       bool
	decided      int
	finished     map[int]importer.Phase
	workers      []processingWorker
	paused       bool
	complete     bool
	workerOffset int
}

type postprocessState struct {
	progress postprocess.Progress
	pulse    int
	running  bool
	skipped  bool
	// plan waits for the user to accept date folders that already exist.
	plan   *postprocess.Plan
	result postprocess.Result
}

var (
	importAccent = lipgloss.AdaptiveColor{Light: "#0F766E", Dark: "#5EEAD4"}
	importMuted  = lipgloss.AdaptiveColor{Light: "#666666", Dark: "#999999"}
	importPanel  = lipgloss.AdaptiveColor{Light: "#EAF4F4", Dark: "#243447"}

	importTitleStyle   = lipgloss.NewStyle().Bold(true).Foreground(importAccent)
	importNoteStyle    = lipgloss.NewStyle().Foreground(importMuted)
	importStepStyle    = lipgloss.NewStyle().Bold(true).Foreground(importMuted)
	importSectionStyle = lipgloss.NewStyle().Bold(true).Foreground(importAccent)
	importHeadingStyle = lipgloss.NewStyle().Bold(true).
				Foreground(lipgloss.AdaptiveColor{Light: "#29243D", Dark: "#F4F1FF"})
	importFilterStyle = lipgloss.NewStyle().Bold(true).
				Foreground(lipgloss.AdaptiveColor{Light: "#ECFEFF", Dark: "#134E4A"}).
				Background(importAccent).
				Padding(0, 1)
	importModalStyle = lipgloss.NewStyle().
				Border(lipgloss.RoundedBorder()).
				BorderForeground(importAccent).
				Background(importPanel)
)

// importModel owns Photo Import workflow state and opens the shared directory picker.
type importModel struct {
	paths                [pathFieldCount]string
	targetIdentities     []os.FileInfo
	extraDestinations    []string
	directoryFieldCount  int
	selectedTarget       int
	addingDestination    bool
	targetScans          []scanSummary
	targetResults        []importer.Result
	targetProcessing     []processingState
	processingTarget     int
	postprocessTarget    int
	stateFailed          bool
	stateFilename        string
	controls             form.Model
	picking              bool
	pickerFor            int
	picker               fileexplorer.Model
	width                int
	height               int
	help                 bool
	stage                importStage
	progress             float64
	scan                 scanSummary
	scanGeneration       int
	refreshing           bool
	parameterFields      datafield.Navigator
	resultFields         datafield.Navigator
	sourceList           scrolllist.Model
	destinationList      scrolllist.Model
	jpegOnlyList         scrolllist.Model
	rawOnlyList          scrolllist.Model
	resultList           scrolllist.Model
	menu                 contextmenu.Model
	menuTarget           string
	pendingListG         bool
	actionNotice         string
	extensionsConfigured bool
	processing           processingState
	postprocess          postprocessState
	postprocessPrompt    bool
	postprocessDialog    confirm.Model
	leaveConfirm         bool
	leaveExits           bool
	leaveWasPaused       bool
	leaveDialog          confirm.Model
	transferCancel       context.CancelFunc
	postprocessCancel    context.CancelFunc
	postprocessUpdates   <-chan tea.Msg
	transferController   *importer.Controller
	transferUpdates      <-chan tea.Msg
	pendingExit          bool
	pendingReturn        bool
	profileNames         []string // the configured profiles, in name order
	profiles             map[string]config.PhotoImportProfile
	profileIndex         int               // the profile under the cursor; len(profileNames) is Manual
	profileFocus         bool              // Setup's cursor is in Profiles
	activeProfile        string            // the profile the scan ran with, "" for Manual
	releaseCheckRename   func()            // set while the profile's destinations are opted in and locked
	profileMissing       map[string]string // per profile, a directory not there when last checked
}

func newImportModel() tui.CommandModel {
	return newImportModelWithStateFile("_dgs-state")
}

func newImportModelWithStateFile(stateFilename string) tui.CommandModel {
	return newImportModelWithSettings(stateFilename, "", "")
}

func newImportModelWithSettings(stateFilename, source string, destinations ...string) tui.CommandModel {
	destination := ""
	if len(destinations) > 0 {
		destination = destinations[0]
	}
	paths := [pathFieldCount]string{
		demoPath("src"),
		demoPath("dst"),
	}
	if source != "" {
		paths[sourceField] = displayPath(expandHome(source))
	}
	if destination != "" {
		paths[destinationField] = displayPath(expandHome(destination))
	}
	m := importModel{
		paths:         paths,
		stateFilename: stateFilename,
		controls: form.New(
			form.Field{ID: sourceID, Kind: form.Path, Label: "Source", Value: paths[sourceField]},
			form.Field{ID: destinationID, Kind: form.Path, Label: "Destination 1", Value: paths[destinationField]},
			form.Field{ID: addTargetID, Kind: form.Button, Label: "Add destination"},
			form.Field{ID: removeTargetID, Kind: form.Button, Label: "Remove destination 1"},
			form.Field{ID: operationID, Kind: form.Radio, Label: "Operation", Value: "Copy", Options: []string{"Copy", "Move"}},
			form.Field{ID: incrementalID, Kind: form.Checkbox, Label: "Incremental", Checked: true},
			form.Field{ID: extensionsID, Kind: form.MultiCheckbox, Label: "Extensions", SelectAll: true},
			form.Field{ID: rangeID, Kind: form.Text, Label: "Range"},
			form.Field{ID: duplicatesID, Kind: form.Option, Label: "Duplicates", Value: "Skip", Options: []string{"Skip", "Replace", "Keep both"}},
			form.Field{ID: parallelID, Kind: form.Number, Label: "Parallelism", Value: "1", Min: 1, Max: importer.MaxWorkers, Step: 1},
			// For SMB and other mounts that cannot refuse an existing name.
			form.Field{ID: checkRenameID, Kind: form.Checkbox, Label: "Check-rename (SMB)"},
			form.Field{ID: deleteStateID, Kind: form.Checkbox, Label: "Delete " + stateFilename, Checked: true},
		),
		parameterFields: datafield.New(
			datafield.Field{ID: "parameters", Row: 0, Col: 0},
			datafield.Field{ID: "summary", Row: 1, Col: 0},
			datafield.Field{ID: "source-results", Row: 0, Col: 1},
			datafield.Field{ID: "destination-results", Row: 0, Col: 2},
			datafield.Field{ID: "jpeg-only-results", Row: 0, Col: 3},
			datafield.Field{ID: "raw-only-results", Row: 1, Col: 3},
		),
		resultFields: datafield.New(
			datafield.Field{ID: "result-files", Row: 0, Col: 0},
			datafield.Field{ID: "result-actions", Row: 0, Col: 1},
		),
		sourceList:      scrolllist.New(),
		destinationList: scrolllist.New(),
		jpegOnlyList:    scrolllist.New(),
		rawOnlyList:     scrolllist.New(),
		resultList:      scrolllist.New(),
		menu:            contextmenu.New(contextmenu.Item{ID: "open", Label: "Open with default app"}),
		width:           80, height: 22,
	}
	if len(destinations) > 1 {
		for _, root := range destinations[1:] {
			m.extraDestinations = append(m.extraDestinations, displayPath(expandHome(root)))
		}
		m.rebuildDirectoryControls()
	}
	return m
}

func demoPath(name string) string {
	path, err := filepath.Abs(filepath.Join("testdata", "photo-import", name))
	if err != nil {
		return filepath.Join("testdata", "photo-import", name)
	}
	return displayPath(path)
}

func scanCmd(generation int, paths [pathFieldCount]string, stateFilename string) tea.Cmd {
	return func() tea.Msg {
		return scanDoneMsg{generation: generation, summary: scanDirectories(paths, stateFilename)}
	}
}

func scanTick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(now time.Time) tea.Msg { return scanTickMsg(now) })
}

func waitTransferUpdate(updates <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		message, ok := <-updates
		if !ok {
			return nil
		}
		return message
	}
}

func scanDirectories(paths [pathFieldCount]string, stateFilenames ...string) scanSummary {
	var summary scanSummary
	stateName := "_dgs-state"
	if len(stateFilenames) > 0 {
		stateName = stateFilenames[0]
	}
	scanTree("SRC", paths[sourceField], stateName, &summary.source, &summary.sourceErrors, &summary.sourceSkipped)
	scanTree("DST", paths[destinationField], stateName, &summary.destination, &summary.destinationErrors, &summary.destinationSkipped)
	if _, err := os.Stat(expandHome(paths[destinationField])); errors.Is(err, fs.ErrNotExist) {
		summary.destinationMissing = true
	}
	classifySidecars(summary.source)
	return summary
}

// scanSource reads Source alone, for the command line: each destination is
// inventoried by the engine itself, so walking one here would be wasted I/O.
func scanSource(root string) scanSummary {
	var summary scanSummary
	scanTree("SRC", root, "", &summary.source, &summary.sourceErrors, &summary.sourceSkipped)
	classifySidecars(summary.source)
	return summary
}

// scanTree inventories one root. side is "SRC" or "DST"; stateName is the
// import-state file name left out of a destination.
func scanTree(side, root, stateName string, target *[]scannedFile, errs, skipped *[]string) {
	root = expandHome(root)
	walkRoot := root
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		walkRoot = resolved
	}
	err := filepath.WalkDir(walkRoot, func(path string, entry fs.DirEntry, walkErr error) error {
		if path != walkRoot && entry != nil {
			// Trash, snapshots and metadata stores are neither photos to
			// import nor copies already imported, readable or not.
			if entry.IsDir() && skipdirs.Skip(entry.Name()) {
				*skipped = append(*skipped, "not scanned "+relativeTo(walkRoot, path))
				return filepath.SkipDir
			}
			// A hidden Source entry is no camera file: AppleDouble "._"
			// companions carry a photo's extension but hold metadata.
			if side == "SRC" && strings.HasPrefix(entry.Name(), ".") {
				*skipped = append(*skipped, "hidden "+relativeTo(walkRoot, path))
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
		}
		if walkErr != nil {
			if path == walkRoot {
				if side == "DST" && errors.Is(walkErr, fs.ErrNotExist) {
					// A Destination that does not exist yet is created by
					// Processing; it simply holds nothing to compare.
					return nil
				}
				return walkErr
			}
			// One unreadable folder must not end the walk: everything after
			// it in lexical order would silently be missing. A hidden one is
			// a system folder (.Trashes, .Spotlight-V100) and holds no
			// photos; anything else is a gap the user has to see.
			if side == "SRC" && entry != nil && strings.HasPrefix(entry.Name(), ".") {
				*skipped = append(*skipped, "unreadable "+relativeTo(walkRoot, path)+": "+walkErr.Error())
			} else {
				*errs = append(*errs, walkErr.Error())
			}
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if side == "DST" && importer.IsImportArtifact(entry.Name(), stateName) {
			*skipped = append(*skipped, "import artifact "+relativeTo(walkRoot, path))
			return nil
		}
		if !entry.Type().IsRegular() {
			// A link could read outside the selected root and a special file
			// can block or never end; neither is a photo.
			kind := "special file"
			if entry.Type()&fs.ModeSymlink != 0 {
				kind = "symbolic link"
			}
			*skipped = append(*skipped, kind+" "+relativeTo(walkRoot, path))
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			*errs = append(*errs, err.Error())
			return nil
		}
		*target = append(*target, scannedFile{side: side, path: filepath.ToSlash(relativeTo(walkRoot, path)), size: info.Size()})
		return nil
	})
	if err != nil {
		*errs = append(*errs, err.Error())
	}
	sort.Slice(*target, func(i, j int) bool { return (*target)[i].path < (*target)[j].path })
}

func relativeTo(root, path string) string {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return relative
}

var rawExtensions = map[string]struct{}{
	"3FR": {}, "ARW": {}, "CR2": {}, "CR3": {}, "DNG": {}, "ERF": {},
	"IIQ": {}, "KDC": {}, "MEF": {}, "MOS": {}, "MRW": {}, "NEF": {},
	"NRW": {}, "ORF": {}, "PEF": {}, "RAF": {}, "RAW": {}, "RW2": {},
	"RWL": {}, "SR2": {}, "SRF": {},
}

func photoKind(path string) mediaKind {
	extension := fileExtension(path)
	if extension == "JPG" || extension == "JPEG" {
		return mediaJPEG
	}
	if _, ok := rawExtensions[extension]; ok {
		return mediaRAW
	}
	return mediaOther
}

func pairKey(path string) string {
	directory := filepath.ToSlash(filepath.Dir(filepath.FromSlash(path)))
	name := filepath.Base(filepath.FromSlash(path))
	extension := filepath.Ext(name)
	return strings.ToLower(filepath.ToSlash(filepath.Join(directory, name[:len(name)-len(extension)])))
}

// classifySidecars is filename-only inventory work. EXIF inspection and
// capture-date destination planning are deliberately outside the current UI
// change.
func classifySidecars(files []scannedFile) {
	jpegByStem := make(map[string]int)
	rawByStem := make(map[string][]int)
	for index := range files {
		files[index].mediaKind = photoKind(files[index].path)
		if files[index].mediaKind == mediaJPEG {
			jpegByStem[pairKey(files[index].path)] = index
		} else if files[index].mediaKind == mediaRAW {
			key := pairKey(files[index].path)
			rawByStem[key] = append(rawByStem[key], index)
		}
	}
	for key, rawIndices := range rawByStem {
		jpegIndex, ok := jpegByStem[key]
		if !ok {
			continue
		}
		files[jpegIndex].hasSidecar = true
		for _, rawIndex := range rawIndices {
			files[rawIndex].hasSidecar = true
		}
	}
}

func (m importModel) Init() tea.Cmd { return nil }

func (m importModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.picking {
			m.sizePicker()
		}
		return m, nil
	case scanTickMsg:
		if m.stage != scanStage {
			return m, nil
		}
		m.progress = min(.92, m.progress+.06)
		return m, scanTick()
	case multipleFileMsg:
		m.processing.decided++
		return m, waitTransferUpdate(m.transferUpdates)
	case multipleTransferEventMsg:
		m.applyMultipleEvent(msg)
		return m, waitTransferUpdate(m.transferUpdates)
	case multipleTransferDoneMsg:
		m.applyMultipleResult(msg)
		if m.pendingExit {
			return m, tea.Quit
		}
		if m.pendingReturn {
			m.pendingReturn = false
			return m.returnToParameters()
		}
		return m, nil
	case scanDoneMsg:
		if msg.generation != m.scanGeneration {
			return m, nil
		}
		if m.refreshing {
			m.refreshing = false
			if m.stage != parameterStage {
				return m, nil
			}
			previous := m.sourceExtensions()
			m.targetScans = msg.targets
			m.scan = msg.summary
			if len(m.targetScans) > m.selectedTarget {
				m.scan = m.targetScans[m.selectedTarget]
			}
			m.refreshExtensions(previous)
			m.syncResultLists()
			m.actionNotice = "Refreshed"
			return m, nil
		}
		if m.stage != scanStage {
			return m, nil
		}
		m.targetScans = msg.targets
		m.scan = msg.summary
		if len(m.targetScans) > m.selectedTarget {
			m.scan = m.targetScans[m.selectedTarget]
		}
		m.configureExtensions()
		m.applyProfileParameters()
		m.syncResultLists()
		m.progress = 1
		m.stage = parameterStage
		m.parameterFields.Set("parameters")
		m.controls.SetFocusID(operationID)
		return m, nil
	case transferEventMsg:
		m.applyTransferEvent(importer.Event(msg))
		return m, waitTransferUpdate(m.transferUpdates)
	case transferDoneMsg:
		m.applyTransferResult(importer.Result(msg))
		if m.pendingExit {
			return m, tea.Quit
		}
		if m.pendingReturn {
			m.pendingReturn = false
			return m.returnToParameters()
		}
		return m, nil
	case postprocessProgressMsg:
		if !m.postprocess.running {
			return m, nil
		}
		m.postprocess.progress = postprocess.Progress(msg)
		return m, waitPostprocessUpdate(m.postprocessUpdates)
	case postprocessPulseMsg:
		if !m.postprocess.running {
			return m, nil
		}
		m.postprocess.pulse++
		return m, waitPostprocessUpdate(m.postprocessUpdates)
	case postprocessPlannedMsg:
		plan := msg.plan
		existing := msg.existing
		if len(existing) == 0 {
			return m.applyPostProcessing(plan)
		}
		if len(m.extraDestinations) > 0 {
			m.postprocess.running = false
			m.postprocess.plan = &plan
		} else {
			m.postprocess = postprocessState{plan: &plan}
		}
		m.postprocessPrompt = true
		m.postprocessDialog = confirm.New(confirm.Config{Title: "DATE FOLDERS ALREADY EXIST", Message: displayPath(plan.Root) + " already has " + strings.Join(existing, ", ") + ". Move photos into them anyway?", Detail: "Skip continues to Result without changing files.", ConfirmLabel: "Continue", CancelLabel: "Skip"})
		return m, nil
	case postprocessDoneMsg:
		m.postprocess.running = false
		if len(m.extraDestinations) > 0 {
			m.postprocess.result.Files = append(m.postprocess.result.Files, msg.result.Files...)
		} else {
			m.postprocess.result = msg.result
		}
		moved := make(map[string]string)
		for _, outcome := range msg.result.Files {
			if outcome.Final != outcome.Original {
				moved[outcome.Original] = outcome.Final
			}
		}
		for index := range m.processing.results {
			if destination, ok := moved[m.processing.results[index].Destination]; ok {
				if m.processing.results[index].PlannedDestination == "" {
					m.processing.results[index].PlannedDestination = m.processing.results[index].Destination
				}
				m.processing.results[index].Destination = destination
			}
		}
		if msg.stateError != nil {
			m.actionNotice = "Post-processing completed, but state update failed: " + msg.stateError.Error()
		}
		for _, file := range msg.result.Files {
			if file.Status == postprocess.Failed && !file.NoDate {
				m.controls.SetChecked(deleteStateID, false)
			}
		}
		if msg.stateError != nil {
			m.stateFailed = true
			m.controls.SetChecked(deleteStateID, false)
		}
		if len(m.extraDestinations) > 0 {
			m.updateTargetOrganization(msg.result)
			m.postprocessTarget++
			if m.postprocessTarget < len(m.targetResults) {
				return m.planNextTargetOrganization()
			}
		}
		return m, nil
	case tea.MouseMsg:
		return m.updateMouse(msg)
	case tea.KeyMsg:
		return m.updateKey(msg)
	default:
		if m.picking {
			var cmd tea.Cmd
			m.picker, _, cmd = m.picker.Update(msg)
			return m, cmd
		}
		return m, nil
	}
}

func (m importModel) updateMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.picking {
		width, height := m.modalSize()
		msg.X -= (m.width-width)/2 + 1
		msg.Y -= (m.height-height)/2 + 4
		var cmd tea.Cmd
		var selected string
		m.picker, selected, cmd = m.picker.Update(msg)
		if selected != "" {
			m.picking = !m.acceptPickedPath(selected)
		}
		return m, cmd
	}
	if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && m.stage == setupStage {
		return m.clickSetup(msg.X, msg.Y)
	}
	if m.stage == resultStage {
		return m.updateResultMouse(msg)
	}
	if m.stage == processingStage && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y >= m.height-4 {
		leftWidth, _ := landscapeColumnWidths(m.width)
		navigation := pageactions.Config{Prev: &pageactions.Action{Destination: "Parameters"}}
		if m.processingComplete() {
			navigation.Next = &pageactions.Action{Destination: m.afterProcessingDestination()}
		}
		switch pageactions.Hit(navigation, leftWidth, msg.X-(m.width-leftWidth), msg.Y-(m.height-4)) {
		case pageactions.Prev:
			m.beginLeaveConfirmation(false)
		case pageactions.Next:
			return m.startPostProcessing()
		}
		return m, nil
	}
	if m.stage == postprocessStage && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y >= m.height-4 && !m.postprocess.running {
		navigation := pageactions.Config{Prev: &pageactions.Action{Destination: "Processing"}, Next: &pageactions.Action{Destination: "Result"}}
		switch pageactions.Hit(navigation, m.width, msg.X, msg.Y-(m.height-4)) {
		case pageactions.Prev:
			m.stage = processingStage
		case pageactions.Next:
			m.openResult()
		}
		return m, nil
	}
	if m.stage != parameterStage || m.width < 140 {
		return m, nil
	}
	m.registerParameterBounds()
	if m.menu.IsOpen() {
		if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress {
			if item, ok := m.menu.Click(msg.X, msg.Y); ok {
				return m.runMenuAction(item.ID)
			}
			m.menu.Close()
		}
		return m, nil
	}
	hit := m.parameterFields.HitAt(msg.X, msg.Y)
	if msg.Action == tea.MouseActionPress && (msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown) {
		delta := -3
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 3
		}
		m.scrollResultList(hit, delta)
		return m, nil
	}
	if msg.Button == tea.MouseButtonRight && msg.Action == tea.MouseActionPress {
		if m.selectHoveredResult(hit, msg.Y) {
			m.menuTarget = hit
			x, y := msg.X, msg.Y
			x = min(x, max(0, m.width-m.menu.Width()))
			y = min(y, max(0, m.height-m.menu.Height()))
			m.menu.Open(x, y)
		}
		return m, nil
	}
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
		return m, nil
	}
	if msg.Y >= m.height-4 {
		return m.clickParameters(msg.X, msg.Y)
	}
	m.selectHoveredResult(hit, msg.Y)
	if m.parameterFields.FocusAt(msg.X, msg.Y) {
		m.pendingListG = false
		if m.parameterFields.Current() == "parameters" {
			return m.clickParameters(msg.X, msg.Y)
		}
	}
	return m, nil
}

func (m importModel) updateResultMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.width < 80 || m.height < 16 {
		return m, nil
	}
	lowerY := lipgloss.Height(fieldset.View("Import result", m.resultHeaderContent(), m.width)) + 1
	lowerHeight := max(8, m.height-lowerY)
	leftWidth, rightWidth := landscapeColumnWidths(m.width)
	cleanupHeight := 5
	integrityHeight := max(5, lowerHeight-cleanupHeight-5)
	cleanupY := lowerY + integrityHeight + 1
	actionsX := rightWidth + 1
	m.resultFields.SetBounds("result-files", datafield.Bounds{X: 0, Y: lowerY, Width: rightWidth, Height: lowerHeight})
	m.resultFields.SetBounds("result-actions", datafield.Bounds{X: actionsX, Y: cleanupY, Width: leftWidth, Height: cleanupHeight})
	if msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && msg.Y >= m.height-4 {
		navigation := resultPageActions()
		switch pageactions.Hit(navigation, leftWidth, msg.X-actionsX, msg.Y-(m.height-4)) {
		case pageactions.Prev:
			if !m.cleanupResultState() {
				return m, nil
			}
			m.restartImport()
		case pageactions.Next:
			m.beginLeaveConfirmation(true)
		}
		return m, nil
	}
	hit := m.resultFields.HitAt(msg.X, msg.Y)
	if hit == "result-files" && msg.Action == tea.MouseActionPress && (msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown) {
		delta := -3
		if msg.Button == tea.MouseButtonWheelDown {
			delta = 3
		}
		m.resultList.Scroll(delta)
		return m, nil
	}
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress || !m.resultFields.FocusAt(msg.X, msg.Y) {
		return m, nil
	}
	if hit == "result-files" {
		m.resultList.SelectRow(msg.Y - lowerY - 2)
		return m, nil
	}
	m.controls.SetFocusID(deleteStateID)
	m.controls.Click([]string{deleteStateID}, msg.X-actionsX-2, msg.Y-cleanupY-1)
	return m, nil
}

func (m importModel) clickSetup(x, y int) (tea.Model, tea.Cmd) {
	contentWidth := min(tui.DefaultContentWidth, max(24, m.width-4))
	pathHeight := lipgloss.Height(m.controls.View(m.directoryPathIDs()))
	profileHeight := 0
	if len(m.profileNames) > 0 {
		profileHeight = lipgloss.Height(fieldset.View("Profiles", m.profilesView(contentWidth-4), contentWidth))
	}
	contentHeight := 11 + pathHeight + profileHeight
	topPadding := max(0, (max(1, m.height-4)-contentHeight)/2)
	left := max(0, (m.width-contentWidth)/2)
	// A profile row: the fieldset's border and blank line come first.
	if row := y - topPadding - 5 - 2; profileHeight > 0 && row >= 0 && row <= len(m.profileNames) {
		m.profileFocus = true
		m.chooseProfile(row)
		return m, nil
	}
	topPadding += profileHeight
	if id, ok := m.controls.Click(m.directoryPathIDs(), x-left-2, y-topPadding-7); ok {
		if id == sourceID {
			return m.openPicker(sourceField)
		}
		if index, ok := m.focusedDestination(); ok {
			m.selectedTarget = index
			return m.openPicker(destinationField)
		}
		if id == addTargetID {
			m.addingDestination = true
			return m.openPicker(destinationField)
		}
		if id == removeTargetID {
			m.removeSelectedTarget()
		}
	}
	if y == topPadding+7+pathHeight+1 {
		_, addWidth, removeWidth := m.directoryButtons(contentWidth - 4)
		localX := x - left - 2
		removeStart := contentWidth - 4 - removeWidth
		addStart := removeStart - 2 - addWidth
		if localX >= addStart && localX < addStart+addWidth {
			m.controls.SetFocusID(addTargetID)
			m.addingDestination = true
			return m.openPicker(destinationField)
		}
		if localX >= removeStart && localX < removeStart+removeWidth {
			m.controls.SetFocusID(removeTargetID)
			m.removeSelectedTarget()
			return m, nil
		}
	}
	if pageactions.Hit(pageactions.Config{Next: &pageactions.Action{Destination: "Parameters"}}, m.width, x, y-(m.height-4)) == pageactions.Next {
		return m.startScan()
	}
	return m, nil
}

func (m importModel) clickParameters(x, y int) (tea.Model, tea.Cmd) {
	layout := m.parameterLayout()
	localX := x - 2
	importIDs := parameterIDs
	if _, ok := m.controls.Click(importIDs, localX, y-2); ok {
		m.syncResultLists()
		return m, nil
	}
	if y >= m.height-4 {
		navigation := pageactions.Config{
			Prev: &pageactions.Action{Destination: "Directories"},
			Next: &pageactions.Action{Destination: "Processing"},
		}
		trailingX := layout.leftWidth + 2*layout.middleWidth + 3
		switch pageactions.Hit(navigation, layout.trailingWidth, x-trailingX, y-(m.height-4)) {
		case pageactions.Prev:
			m.stage = setupStage
			m.controls.SetFocusID(destinationID)
			return m, nil
		case pageactions.Next:
			return m.startProcessing()
		}
	}
	return m, nil
}

func (m *importModel) registerParameterBounds() {
	layout := m.parameterLayout()
	m.parameterFields.SetBounds("parameters", datafield.Bounds{X: 0, Y: 0, Width: layout.leftWidth, Height: layout.parameterHeight})
	m.parameterFields.SetBounds("summary", datafield.Bounds{X: 0, Y: layout.parameterHeight + 1, Width: layout.leftWidth, Height: layout.summaryHeight})
	sourceX := layout.leftWidth + 1
	destinationX := sourceX + layout.middleWidth + 1
	trailingX := destinationX + layout.middleWidth + 1
	m.parameterFields.SetBounds("source-results", datafield.Bounds{X: sourceX, Y: 0, Width: layout.middleWidth, Height: m.height})
	m.parameterFields.SetBounds("destination-results", datafield.Bounds{X: destinationX, Y: 0, Width: layout.middleWidth, Height: m.height})
	m.parameterFields.SetBounds("jpeg-only-results", datafield.Bounds{X: trailingX, Y: 0, Width: layout.trailingWidth, Height: layout.exceptionHeight})
	m.parameterFields.SetBounds("raw-only-results", datafield.Bounds{X: trailingX, Y: layout.exceptionHeight + 1, Width: layout.trailingWidth, Height: layout.exceptionHeight})
}

func (m *importModel) scrollResultList(id string, delta int) {
	layout := m.parameterLayout()
	switch id {
	case "source-results":
		m.sourceList.SetSize(max(1, layout.middleWidth-4), max(1, m.height-4))
		m.sourceList.Scroll(delta)
	case "destination-results":
		m.destinationList.SetSize(max(1, layout.middleWidth-4), max(1, m.height-4))
		m.destinationList.Scroll(delta)
	case "jpeg-only-results":
		m.jpegOnlyList.SetSize(max(1, layout.trailingWidth-4), max(1, layout.exceptionHeight-4))
		m.jpegOnlyList.Scroll(delta)
	case "raw-only-results":
		m.rawOnlyList.SetSize(max(1, layout.trailingWidth-4), max(1, layout.exceptionHeight-4))
		m.rawOnlyList.Scroll(delta)
	}
}

func (m importModel) updateKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.leaveConfirm {
		var decision confirm.Decision
		m.leaveDialog, decision = m.leaveDialog.Update(key)
		switch decision {
		case confirm.Confirmed:
			m.leaveConfirm = false
			if m.stage == resultStage && !m.cleanupResultState() {
				return m, nil
			}
			if m.transferCancel != nil && !m.processingComplete() {
				m.pendingExit = m.leaveExits
				m.pendingReturn = !m.leaveExits
				m.transferCancel()
				return m, nil
			}
			if m.leaveExits {
				return m, tea.Quit
			}
			return m.returnToParameters()
		case confirm.Cancelled:
			m.leaveConfirm = false
			if !m.leaveWasPaused && !m.processingComplete() {
				m.processing.paused = false
				m.transferController.Resume()
			}
		}
		return m, nil
	}
	if m.menu.IsOpen() {
		switch key {
		case "esc":
			m.menu.Close()
		case "up", "k":
			m.menu.Move(-1)
		case "down", "j":
			m.menu.Move(1)
		case "enter":
			if item, ok := m.menu.Selected(); ok {
				m.menu.Close()
				return m.runMenuAction(item.ID)
			}
		}
		return m, nil
	}
	if m.stage == scanStage {
		if key == "esc" {
			m.scanGeneration++
			m.stage = setupStage
			m.controls.SetFocusID(destinationID)
		}
		return m, nil
	}
	if m.stage == processingStage {
		switch key {
		case "esc", "q", "ctrl+c":
			m.beginLeaveConfirmation(key != "esc")
		case "p":
			m.processing.paused = !m.processing.paused
			if m.processing.paused {
				m.transferController.Pause()
			} else {
				m.transferController.Resume()
			}
		case "up", "k":
			m.processing.workerOffset = max(0, m.processing.workerOffset-1)
		case "down", "j":
			m.processing.workerOffset = min(max(0, m.progressWorkerCount()-1), m.processing.workerOffset+1)
		case "g", "home":
			m.processing.workerOffset = 0
		case "G", "end":
			m.processing.workerOffset = max(0, m.progressWorkerCount()-1)
		case "enter", form.PrimaryActionKey:
			if m.processingComplete() {
				return m.startPostProcessing()
			}
		}
		return m, nil
	}
	if m.stage == postprocessStage {
		if m.postprocessPrompt {
			var decision confirm.Decision
			m.postprocessDialog, decision = m.postprocessDialog.Update(key)
			switch decision {
			case confirm.Confirmed:
				m.postprocessPrompt = false
				if m.postprocess.plan != nil {
					return m.applyPostProcessing(*m.postprocess.plan)
				}
				return m.runPostProcessing()
			case confirm.Cancelled:
				m.postprocessPrompt = false
				if len(m.extraDestinations) > 0 && m.postprocess.plan != nil {
					// Skip declines only this root's existing date folders.
					// Earlier targets keep their outcomes; later ones still run.
					return m.skipTargetOrganization()
				}
				m.postprocess = postprocessState{skipped: true}
				m.openResult()
			}
			return m, nil
		}
		if m.postprocess.running {
			return m, nil
		}
		switch key {
		case "enter", form.PrimaryActionKey:
			m.openResult()
		case "esc":
			m.stage = processingStage
		case "q", "ctrl+c":
			m.beginLeaveConfirmation(true)
		}
		return m, nil
	}
	if m.stage == resultStage {
		if key == "esc" || key == "q" || key == "ctrl+c" {
			m.beginLeaveConfirmation(true)
			return m, nil
		}
		if key == "r" {
			if !m.cleanupResultState() {
				return m, nil
			}
			m.restartImport()
			return m, nil
		}
		if m.resultFields.Move(key) {
			if m.resultFields.Current() == "result-actions" {
				m.controls.SetFocusID(deleteStateID)
			}
			return m, nil
		}
		if m.resultFields.Current() == "result-files" {
			switch key {
			case "up", "k":
				m.resultList.Move(-1)
			case "down", "j":
				m.resultList.Move(1)
			case "g", "home":
				m.resultList.First()
			case "G", "end":
				m.resultList.Last()
			case "left", "h":
				m.resultList.Pan(-4)
			case "right", "l":
				m.resultList.Pan(4)
			}
			return m, nil
		}
		if m.controls.HandleInteraction(key) {
			return m, nil
		}
		return m, nil
	}
	if m.stage == parameterStage && key == "esc" {
		m.endCheckRename()
		m.stage = setupStage
		m.controls.SetFocusID(destinationID)
		return m, nil
	}
	if m.picking {
		if key == "esc" && !m.picker.HasDialog() {
			m.picking = false
			m.addingDestination = false
			return m, nil
		}
		var selected string
		var cmd tea.Cmd
		m.picker, selected, cmd = m.picker.Update(msg)
		if selected != "" {
			m.picking = !m.acceptPickedPath(selected)
		}
		return m, cmd
	}

	if m.stage == parameterStage && key == "r" && !m.controls.IsActive() {
		return m.refreshScan()
	}
	if m.stage == parameterStage && m.parameterFields.Move(key) {
		if m.parameterFields.Current() == "parameters" {
			m.controls.SetFocusID(operationID)
		}
		return m, nil
	}
	if m.stage == parameterStage && m.listFocused() {
		if key == " " {
			return m.openSelected(true)
		}
		if m.updateListNavigation(key) {
			return m, nil
		}
	}
	if m.stage == parameterStage && !m.controls.IsActive() && (key == "[" || key == "]") && len(m.extraDestinations) > 0 {
		delta := 1
		if key == "[" {
			delta = -1
		}
		m.selectTarget((m.selectedTarget + delta + len(m.destinationRoots())) % len(m.destinationRoots()))
		return m, nil
	}
	if m.stage == setupStage {
		if next, cmd, ok := m.updateProfileKey(key); ok {
			return next, cmd
		}
	}
	controlsActive := m.stage == setupStage || m.parameterFields.Current() == "parameters"
	if controlsActive && m.controls.HandleInteraction(key) {
		if m.stage == parameterStage {
			m.syncResultLists()
		}
		m.help = false
		return m, nil
	}
	visibleIDs := m.setupControlIDs()
	if m.stage == parameterStage {
		visibleIDs = parameterIDs
	}
	if controlsActive && m.controls.UpdateNavigationWithin(visibleIDs, key) {
		if m.stage == setupStage {
			if index, ok := m.focusedDestination(); ok {
				m.selectedTarget = index
				m.rebuildDirectoryControls()
			}
		}
		m.help = false
		return m, nil
	}
	if m.stage == setupStage && key == "backspace" {
		if index, ok := m.focusedDestination(); ok {
			m.selectedTarget = index
			m.removeSelectedTarget()
			return m, nil
		}
	}
	switch key {
	case "enter":
		m.help = false
		if m.stage == setupStage {
			if index, ok := m.focusedDestination(); ok {
				m.selectedTarget = index
				return m.openPicker(destinationField)
			}
		}
		switch m.controls.FocusedID() {
		case sourceID:
			return m.openPicker(sourceField)
		case destinationID:
			return m.openPicker(destinationField)
		case addTargetID:
			m.addingDestination = true
			return m.openPicker(destinationField)
		case removeTargetID:
			m.removeSelectedTarget()
			return m, nil
		}
	case form.PrimaryActionKey:
		m.help = false
		if m.stage == setupStage {
			return m.startScan()
		}
		return m.startProcessing()
	case "?":
		m.help = !m.help
	}
	return m, nil
}

func (m importModel) listFocused() bool {
	current := m.parameterFields.Current()
	return current == "source-results" || current == "destination-results" || current == "jpeg-only-results" || current == "raw-only-results"
}

func (m *importModel) updateListNavigation(key string) bool {
	list := m.activeResultList()
	if list == nil {
		return false
	}
	m.sizeResultList(list, m.parameterFields.Current())
	if key == "g" {
		if m.pendingListG {
			list.First()
			m.pendingListG = false
		} else {
			m.pendingListG = true
		}
		return true
	}
	m.pendingListG = false
	switch key {
	case "down", "j":
		list.Move(1)
	case "up", "k":
		list.Move(-1)
	case "G":
		list.Last()
	case "left", "h":
		list.Pan(-2)
	case "right", "l":
		list.Pan(2)
	default:
		return false
	}
	return true
}

func (m *importModel) activeResultList() *scrolllist.Model {
	if m.parameterFields.Current() == "source-results" {
		return &m.sourceList
	}
	if m.parameterFields.Current() == "destination-results" {
		return &m.destinationList
	}
	if m.parameterFields.Current() == "jpeg-only-results" {
		return &m.jpegOnlyList
	}
	if m.parameterFields.Current() == "raw-only-results" {
		return &m.rawOnlyList
	}
	return nil
}

func (m *importModel) sizeResultList(list *scrolllist.Model, id string) {
	layout := m.parameterLayout()
	width, height := layout.middleWidth, m.height
	if id == "jpeg-only-results" || id == "raw-only-results" {
		width, height = layout.trailingWidth, layout.exceptionHeight
	}
	list.SetSize(max(1, width-4), max(1, height-4))
}

func (m *importModel) syncResultLists() {
	toItems := func(files []scannedFile) []scrolllist.Item {
		items := make([]scrolllist.Item, len(files))
		for index, file := range files {
			items[index] = scrolllist.Item{ID: file.path, Label: file.path}
		}
		return items
	}
	m.sourceList.SetItems(toItems(m.filteredSource()))
	m.destinationList.SetItems(toItems(m.scan.destination))
	m.jpegOnlyList.SetItems(toItems(m.orphanFiles(mediaJPEG)))
	m.rawOnlyList.SetItems(toItems(m.orphanFiles(mediaRAW)))
}

func (m importModel) orphanFiles(kind mediaKind) []scannedFile {
	files := make([]scannedFile, 0)
	for _, file := range m.filteredSource() {
		if file.mediaKind == kind && !file.hasSidecar {
			files = append(files, file)
		}
	}
	return files
}

func (m *importModel) configureExtensions() {
	m.controls.SetOptions(extensionsID, m.sourceExtensions(), true)
	m.extensionsConfigured = true
}

func (m importModel) sourceExtensions() []string {
	seen := make(map[string]struct{})
	for _, file := range m.scan.source {
		seen[fileExtension(file.path)] = struct{}{}
	}
	extensions := make([]string, 0, len(seen))
	for extension := range seen {
		extensions = append(extensions, extension)
	}
	sort.Strings(extensions)
	return extensions
}

// refreshExtensions keeps the user's extension choices and selects only
// extensions that did not exist before the refresh.
func (m *importModel) refreshExtensions(previous []string) {
	selected := m.controls.Values(extensionsID)
	for _, extension := range m.sourceExtensions() {
		if !slices.Contains(previous, extension) {
			selected = append(selected, extension)
		}
	}
	m.controls.SetValues(extensionsID, selected)
	m.controls.SetOptions(extensionsID, m.sourceExtensions(), false)
}

func (m importModel) filteredSource() []scannedFile {
	if !m.extensionsConfigured {
		return m.scan.source
	}
	selected := make(map[string]struct{})
	for _, extension := range m.controls.Values(extensionsID) {
		selected[extension] = struct{}{}
	}
	files := make([]scannedFile, 0, len(m.scan.source))
	for _, file := range m.scan.source {
		if _, ok := selected[fileExtension(file.path)]; ok {
			files = append(files, file)
		}
	}
	// An invalid Range filters nothing here; Processing refuses it.
	if within, err := parseDateRange(m.controls.Value(rangeID)); err == nil && within.set() {
		files, _ = withinRange(files, m.scan.days, within)
	}
	return files
}

func fileExtension(path string) string {
	extension := photofile.ExtensionKey(filepath.Ext(path))
	if extension == "" {
		return "NO EXTENSION"
	}
	return extension
}

func (m *importModel) selectHoveredResult(id string, mouseY int) bool {
	layout := m.parameterLayout()
	switch id {
	case "source-results":
		m.sizeResultList(&m.sourceList, id)
		return m.sourceList.SelectRow(mouseY - 3)
	case "destination-results":
		m.sizeResultList(&m.destinationList, id)
		return m.destinationList.SelectRow(mouseY - 3)
	case "jpeg-only-results":
		m.sizeResultList(&m.jpegOnlyList, id)
		return m.jpegOnlyList.SelectRow(mouseY - 3)
	case "raw-only-results":
		m.sizeResultList(&m.rawOnlyList, id)
		return m.rawOnlyList.SelectRow(mouseY - layout.exceptionHeight - 4)
	default:
		return false
	}
}

func (m importModel) selectedPath(target string) (string, bool) {
	list, root := m.sourceList, m.paths[sourceField]
	if target == "destination-results" {
		list, root = m.destinationList, m.selectedDestination()
	} else if target == "jpeg-only-results" {
		list = m.jpegOnlyList
	} else if target == "raw-only-results" {
		list = m.rawOnlyList
	}
	item, ok := list.Selected()
	if !ok {
		return "", false
	}
	return filepath.Join(expandHome(root), filepath.FromSlash(item.ID)), true
}

func (m importModel) openSelected(quickLook bool) (tea.Model, tea.Cmd) {
	path, ok := m.selectedPath(m.parameterFields.Current())
	if !ok {
		return m, nil
	}
	m.actionNotice = "Opening " + filepath.Base(path)
	return m, openFileCmd(path, quickLook)
}

func (m importModel) runMenuAction(id string) (tea.Model, tea.Cmd) {
	if id != "open" {
		return m, nil
	}
	path, ok := m.selectedPath(m.menuTarget)
	if !ok {
		return m, nil
	}
	m.actionNotice = "Opening " + filepath.Base(path)
	return m, openFileCmd(path, false)
}

func openFileCmd(path string, quickLook bool) tea.Cmd {
	return func() tea.Msg {
		var command *exec.Cmd
		switch {
		case runtime.GOOS == "darwin" && quickLook:
			command = exec.Command("qlmanage", "-p", path)
		case runtime.GOOS == "darwin":
			command = exec.Command("open", path)
		default:
			command = exec.Command("xdg-open", path)
		}
		return command.Start()
	}
}

// buildJobs mirrors the scanned Source hierarchy under Destination. Using the
// relative path rather than the basename keeps files that share a name in
// different Source subdirectories on distinct destinations, so a single batch
// never contains two jobs competing for one final name or one .dgs-part file.
func buildJobs(sourceRoot, destinationRoot string, files []scannedFile) []importer.Job {
	jobs := make([]importer.Job, 0, len(files))
	for _, file := range files {
		relative := filepath.FromSlash(file.path)
		jobs = append(jobs, importer.Job{
			Source:      filepath.Join(sourceRoot, relative),
			Destination: filepath.Join(destinationRoot, relative),
		})
	}
	return jobs
}

func (m importModel) startProcessing() (tea.Model, tea.Cmd) {
	if m.controls.Value(duplicatesID) == "Replace" {
		m.actionNotice = "Replace is unavailable until atomic backup and rollback are implemented"
		return m, nil
	}
	if _, err := parseDateRange(m.controls.Value(rangeID)); err != nil {
		m.actionNotice = err.Error()
		return m, nil
	}
	if len(m.scan.sourceErrors) > 0 {
		m.actionNotice = fmt.Sprintf("Source scan incomplete (%d unreadable): %s — fix access and press r to rescan", len(m.scan.sourceErrors), m.scan.sourceErrors[0])
		return m, nil
	}
	if m.controls.Checked(incrementalID) && len(m.scan.destinationErrors) > 0 {
		m.actionNotice = "Destination scan incomplete — fix access and press r to rescan"
		return m, nil
	}
	if err := importer.ValidateRoots(expandHome(m.paths[sourceField]), expandHome(m.paths[destinationField])); err != nil {
		m.actionNotice = err.Error()
		return m, nil
	}
	if m.controls.Checked(checkRenameID) && m.releaseCheckRename == nil {
		roots := make([]string, 0, len(m.destinationRoots()))
		for _, root := range m.destinationRoots() {
			roots = append(roots, expandHome(root))
		}
		release, err := allowCheckRename(io.Discard, roots)
		if err != nil {
			m.actionNotice = err.Error()
			return m, nil
		}
		m.releaseCheckRename = release
	}
	roots := make([]string, 0, len(m.destinationRoots()))
	for _, root := range m.destinationRoots() {
		roots = append(roots, expandHome(root))
	}
	if err := checkPublication(roots); err != nil {
		m.endCheckRename()
		m.actionNotice = err.Error()
		return m, nil
	}
	if len(m.extraDestinations) > 0 {
		return m.startMultipleProcessing()
	}
	// A previous multi-target batch must not leave its per-target view behind.
	m.targetProcessing, m.targetResults, m.targetIdentities = nil, nil, nil
	files := append([]scannedFile(nil), m.filteredSource()...)
	sourceRoot := expandHome(m.paths[sourceField])
	destinationRoot := expandHome(m.paths[destinationField])
	jobs := buildJobs(sourceRoot, destinationRoot, files)
	operation := importer.Copy
	if m.controls.Value(operationID) == "Move" {
		operation = importer.Move
	}
	conflict := importer.Skip
	if m.controls.Value(duplicatesID) == "Keep both" {
		conflict = importer.KeepBoth
	}
	controller := &importer.Controller{}
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan importer.Event, max(16, len(jobs)))
	updates := make(chan tea.Msg, max(16, len(jobs)))
	plan := importer.Plan{
		Jobs: jobs, Operation: operation, Conflict: conflict,
		Workers:         max(1, m.controls.IntValue(parallelID)),
		StatePath:       filepath.Join(destinationRoot, m.stateFilename),
		DestinationRoot: destinationRoot,
		SourceRoot:      sourceRoot,
		Incremental:     m.controls.Checked(incrementalID),
		Controller:      controller,
	}
	m.stage = processingStage
	m.actionNotice = ""
	m.processing = processingState{files: files, finished: make(map[int]importer.Phase)}
	count := max(1, m.controls.IntValue(parallelID))
	m.processing.workers = make([]processingWorker, count)
	for index := range m.processing.workers {
		m.processing.workers[index] = processingWorker{number: index + 1, jobIndex: -1, phase: workerIdle}
	}
	m.transferCancel = cancel
	m.transferController = controller
	m.transferUpdates = updates
	go func() {
		resultChannel := make(chan importer.Result, 1)
		go func() {
			resultChannel <- importer.Run(ctx, plan, events)
			close(events)
		}()
		for event := range events {
			updates <- transferEventMsg(event)
		}
		updates <- transferDoneMsg(<-resultChannel)
		close(updates)
	}()
	return m, waitTransferUpdate(updates)
}

func (m importModel) startPostProcessing() (tea.Model, tea.Cmd) {
	m.actionNotice = ""
	m.stage = postprocessStage
	m.postprocessPrompt = true
	m.postprocessDialog = confirm.New(confirm.Config{Title: "ORGANIZE BY CAPTURE DATE?", Message: "Move imported JPG and RAW files into YYYYMMDD folders?", Detail: "Skip continues to Result without changing files.", ConfirmLabel: "Organize", CancelLabel: "Skip"})
	if profile, ok := m.profile(); ok && profile.Organize {
		m.postprocessDialog = m.postprocessDialog.ConfirmChosen()
	}
	return m, nil
}

func (m importModel) runPostProcessing() (tea.Model, tea.Cmd) {
	if len(m.extraDestinations) > 0 {
		m.postprocessTarget = 0
		m.postprocess = postprocessState{running: true}
		return m.planNextTargetOrganization()
	}
	sourceRoot := expandHome(m.paths[sourceField])
	root := expandHome(m.paths[destinationField])
	files := make([]postprocess.File, 0, len(m.processing.results))
	existing := make([]postprocess.ExistingFile, 0)
	for _, result := range m.processing.results {
		if !imported(result.Phase) {
			continue
		}
		file := postprocess.File{Source: result.Source, Path: result.Destination}
		if result.Existing || result.Phase == importer.PhaseAlreadyPresent {
			if photoKind(result.Source) != mediaOther {
				existing = append(existing, postprocess.ExistingFile{File: file, Digest: result.DestinationHash, Size: result.Size})
			}
			if !unorganized(sourceRoot, root, result) {
				continue
			}
		}
		files = append(files, file)
	}
	m.postprocess = postprocessState{running: true}
	return m.startOrganizationTask(func(ctx context.Context, report func(postprocess.Progress)) tea.Msg {
		plan := postprocess.NewPlanWithProgress(ctx, root, files, existing, report)
		report(postprocess.Progress{Phase: "Checking existing date folders"})
		return postprocessPlannedMsg{plan: plan, existing: plan.ExistingDates()}
	})
}

// unorganized reports a file found already imported that still stands where
// Import places files, mirroring its Source folder: an earlier run copied it
// but was interrupted, or skipped organizing, before it reached a date folder.
// It is organized with this batch, so a shot is not split between the two.
// A copy found anywhere else is left where it is.
func unorganized(sourceRoot, destinationRoot string, result importer.FileResult) bool {
	source, err := filepath.Rel(sourceRoot, result.Source)
	if err != nil {
		return false
	}
	destination, err := filepath.Rel(destinationRoot, result.Destination)
	if err != nil || destination == ".." || strings.HasPrefix(destination, ".."+string(filepath.Separator)) {
		return false
	}
	return filepath.Dir(source) == filepath.Dir(destination)
}

// Close stops reading for a pending organize step when the shell leaves this
// command. A transfer still running is cancelled the same way.
// endCheckRename releases the destinations' locks once nothing more is
// published into them: at Result, back at Parameters, or on close.
func (m *importModel) endCheckRename() {
	if m.releaseCheckRename != nil {
		m.releaseCheckRename()
		m.releaseCheckRename = nil
	}
}

func (m importModel) Close() {
	m.endCheckRename()
	if m.postprocessCancel != nil {
		m.postprocessCancel()
	}
	if m.transferCancel != nil {
		m.transferCancel()
	}
}

func (m importModel) applyPostProcessing(plan postprocess.Plan) (tea.Model, tea.Cmd) {
	statePath := filepath.Join(plan.Root, m.stateFilename)
	if len(m.extraDestinations) > 0 {
		m.postprocess.running = true
		m.postprocess.plan = nil
	} else {
		m.postprocess = postprocessState{running: true}
	}
	return m.startOrganizationTask(func(ctx context.Context, report func(postprocess.Progress)) tea.Msg {
		result := postprocess.ApplyWithProgress(ctx, plan, report)
		moved := make(map[string]string)
		for _, outcome := range result.Files {
			if outcome.Final != outcome.Original {
				moved[outcome.Original] = outcome.Final
			}
		}
		report(postprocess.Progress{Phase: "Saving import state"})
		return postprocessDoneMsg{result: result, stateError: importer.UpdateDestinations(statePath, moved)}
	})
}

func (m *importModel) openResult() {
	m.endCheckRename()
	if len(m.extraDestinations) > 0 {
		m.openMultipleResult()
		return
	}
	organized := make(map[string]postprocess.Outcome)
	for _, outcome := range m.postprocess.result.Files {
		organized[outcome.Final] = outcome
	}
	items := make([]scrolllist.Item, 0, len(m.processing.results))
	for _, result := range m.processing.results {
		label := fmt.Sprintf("✓  %s  ·  %s  ·  SHA-256 MATCH", filepath.Base(result.Destination), formatBytes(result.Size))
		if outcome, ok := organized[result.Destination]; ok && outcome.Status == postprocess.Moved {
			label = fmt.Sprintf("✓  %s/%s  ·  %s  ·  SHA-256 MATCH", outcome.Date, filepath.Base(result.Destination), formatBytes(result.Size))
		}
		if result.Phase == importer.PhaseSkipped {
			label = fmt.Sprintf("–  %s  ·  conflict skipped", filepath.Base(result.Destination))
			if result.Warning == importer.ConflictNotImported {
				label = fmt.Sprintf("!  %s  ·  %s", filepath.Base(result.Source), result.Warning)
			}
		}
		if result.Existing || result.Phase == importer.PhaseAlreadyPresent {
			label = fmt.Sprintf("✓  %s  ·  already present · SHA-256 MATCH", relativeTo(expandHome(m.paths[destinationField]), result.Destination))
		}
		if result.Phase == importer.PhaseSourceKept {
			label += "  ·  source kept: " + result.Error
		}
		if result.Phase == importer.PhaseFailed || result.Phase == importer.PhaseUndetermined || result.Phase == importer.PhasePending {
			label = fmt.Sprintf("!  %s  ·  %s", filepath.Base(result.Source), result.Error)
		}
		if result.Warning != "" && result.Warning != importer.ConflictNotImported {
			label += "  ·  " + result.Warning
		}
		items = append(items, scrolllist.Item{
			ID: result.Source, Label: label,
		})
	}
	m.resultList.SetItems(items)
	m.resultFields.Set("result-files")
	m.stage = resultStage
}

func (m importModel) processingComplete() bool {
	return m.processing.complete
}

func (m *importModel) workerForJob(index int) *processingWorker {
	for workerIndex := range m.processing.workers {
		if m.processing.workers[workerIndex].jobIndex == index {
			return &m.processing.workers[workerIndex]
		}
	}
	for workerIndex := range m.processing.workers {
		if m.processing.workers[workerIndex].jobIndex < 0 {
			m.processing.workers[workerIndex].jobIndex = index
			if index >= 0 && index < len(m.processing.files) {
				m.processing.workers[workerIndex].file = m.processing.files[index]
			}
			return &m.processing.workers[workerIndex]
		}
	}
	return nil
}

func (m *importModel) applyTransferEvent(event importer.Event) {
	if event.Phase == importer.PhaseInventory {
		m.processing.inventory = int(event.Bytes)
		return
	}
	var worker *processingWorker
	if event.Worker > 0 && event.Worker <= len(m.processing.workers) {
		worker = &m.processing.workers[event.Worker-1]
		if finalPhase(event.Phase) && worker.jobIndex >= 0 && worker.jobIndex != event.Index {
			// A coordinator completion may follow this worker's next file.
			// Count completion without replacing the newer file's display.
			detached := processingWorker{}
			worker = &detached
		} else {
			worker.jobIndex = event.Index
			if event.Index >= 0 && event.Index < len(m.processing.files) {
				worker.file = m.processing.files[event.Index]
			}
		}
	} else {
		worker = m.workerForJob(event.Index)
	}
	if worker == nil {
		return
	}
	worker.event = event
	switch event.Phase {
	case importer.PhaseCheckingSource, importer.PhaseCheckingDestination:
		worker.phase = workerChecking
		if event.Phase == importer.PhaseCheckingDestination {
			worker.phase = workerCheckingDestination
		}
	case importer.PhaseCopying:
		worker.phase = workerCopying
	case importer.PhaseVerifying:
		worker.phase = workerVerifying
	case importer.PhasePublishing, importer.PhaseDeletingSource:
		worker.phase = workerPublishing
	case importer.PhaseComplete, importer.PhaseAlreadyPresent, importer.PhaseSourceKept, importer.PhaseSkipped, importer.PhaseFailed, importer.PhaseUndetermined:
		m.processing.finished[event.Index] = event.Phase
		if event.Phase == importer.PhaseSourceKept {
			m.processing.sourceKept++
		}
		if event.Existing || event.Phase == importer.PhaseAlreadyPresent {
			m.processing.existing++
		}
		if imported(event.Phase) && event.Index >= 0 && event.Index < len(m.processing.files) {
			m.processing.verified = append(m.processing.verified, m.processing.files[event.Index])
		}
		if event.Phase == importer.PhaseSkipped {
			m.processing.skipped++
		}
		if event.Phase == importer.PhaseFailed || event.Phase == importer.PhaseUndetermined {
			m.processing.failed++
		}
		worker.phase = workerDone
		worker.jobIndex = -1
	}
	if event.Total > 0 {
		worker.progress = min(100, int(event.Bytes*100/event.Total))
	}
	worker.sourceHash = event.SourceHash
	worker.destinationHash = event.DestinationHash
}

func (m *importModel) applyTransferResult(result importer.Result) {
	m.processing.results = result.Files
	if result.StateError != nil {
		// Verified files remain verified; only resume for a later retry is lost.
		m.actionNotice = "Could not persist " + m.stateFilename + ": " + result.StateError.Error()
	}
	m.processing.verified = nil
	m.processing.failed, m.processing.skipped, m.processing.sourceKept = 0, 0, 0
	m.processing.existing, m.processing.conflicts = 0, 0
	m.processing.earlierKept = 0
	if state, err := importer.LoadState(filepath.Join(expandHome(m.paths[destinationField]), m.stateFilename)); err == nil {
		m.processing.earlierKept = importer.EarlierSourceKept(state)
	}
	for _, item := range result.Files {
		if item.Warning == importer.ConflictNotImported {
			m.processing.conflicts++
		}
		if item.Existing || item.Phase == importer.PhaseAlreadyPresent {
			m.processing.existing++
		}
		if item.Phase == importer.PhaseSourceKept {
			m.processing.sourceKept++
		}
		if imported(item.Phase) && item.Index >= 0 && item.Index < len(m.processing.files) {
			m.processing.verified = append(m.processing.verified, m.processing.files[item.Index])
		}
		if item.Phase == importer.PhaseFailed || item.Phase == importer.PhaseUndetermined || item.Phase == importer.PhasePending {
			m.processing.failed++
		}
		if item.Phase == importer.PhaseSkipped {
			m.processing.skipped++
		}
	}
	for index := range m.processing.workers {
		m.processing.workers[index].phase = workerDone
		m.processing.workers[index].jobIndex = -1
	}
	m.processing.complete = true
	m.processing.paused = false
	// An unfinished batch keeps its state by default: without Incremental, a
	// later run needs those records to finish a kept Move or resume a copy.
	m.controls.SetChecked(deleteStateID, m.batchFinished())
}

// batchFinished reports a state file with nothing left to do: no failed,
// undetermined, unstarted, source-kept or not-imported file in this batch,
// and no source-kept Move of an earlier batch recorded beside it.
func (m importModel) batchFinished() bool {
	for _, file := range m.postprocess.result.Files {
		if file.Status == postprocess.Failed && !file.NoDate {
			return false
		}
	}

	return !m.stateFailed && m.processing.failed == 0 && m.processing.sourceKept == 0 && m.processing.conflicts == 0 && m.processing.earlierKept == 0
}

func (m importModel) startScan() (tea.Model, tea.Cmd) {
	m.activeProfile = m.matchingProfile()
	m.stage = scanStage
	m.refreshing = false
	m.scanGeneration++
	m.progress = 0
	generation := m.scanGeneration
	return m, tea.Batch(m.scanAllTargetsCmd(generation), scanTick())
}

// returnToParameters reopens Parameters after Processing and re-reads both
// roots: a Move has removed sources and every run adds destination files, so
// the earlier inventory no longer describes either folder.
func (m importModel) returnToParameters() (tea.Model, tea.Cmd) {
	m.endCheckRename()
	m.stage = parameterStage
	m.refreshing = false
	return m.refreshScan()
}

// refreshScan re-reads both directories in place so Parameters reflects
// changes made outside the tool without losing focus or selections.
func (m importModel) refreshScan() (tea.Model, tea.Cmd) {
	if m.refreshing {
		return m, nil
	}
	m.scanGeneration++
	m.refreshing = true
	m.actionNotice = ""
	return m, m.scanAllTargetsCmd(m.scanGeneration)
}

func (m importModel) openPicker(field int) (tea.Model, tea.Cmd) {
	m.actionNotice = ""
	width, height := m.modalSize()
	m.picker = fileexplorer.New(
		pickerStart(m.pickerPath(field)),
		width-2,
		height-6,
		fileexplorer.WithFilter(fileexplorer.Directories()),
	)
	m.pickerFor = field
	m.picking = true
	return m, m.picker.Init()
}

func (m *importModel) sizePicker() {
	width, height := m.modalSize()
	m.picker.SetSize(width-2, height-6)
}

func (m importModel) modalSize() (int, int) {
	width := min(92, m.width-4)
	height := min(30, m.height-2)
	return max(20, width), max(8, height)
}

func pickerStart(path string) string {
	path = expandHome(path)
	for path != "" {
		info, err := os.Stat(path)
		if err == nil {
			if info.IsDir() {
				return path
			}
			return filepath.Dir(path)
		}
		parent := filepath.Dir(path)
		if parent == path {
			break
		}
		path = parent
	}
	return "."
}

func expandHome(path string) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~/"))
}

func displayPath(path string) string {
	cleaned := filepath.Clean(path)
	home, err := os.UserHomeDir()
	if err == nil && (cleaned == home || strings.HasPrefix(cleaned, home+string(filepath.Separator))) {
		return "~" + strings.TrimPrefix(cleaned, home)
	}
	return cleaned
}

func (m importModel) View() string {
	if m.stage == resultStage {
		return m.resultView()
	}
	if m.stage == postprocessStage {
		return m.postprocessView()
	}
	if m.stage == processingStage {
		return m.processingView()
	}
	if m.stage == scanStage {
		return m.scanView()
	}
	content := m.setupView()
	if m.stage == parameterStage {
		content = m.parameterView()
	}
	if m.help && !m.picking {
		content = lipgloss.JoinVertical(
			lipgloss.Left,
			importTitleStyle.Render("PHOTO IMPORT HELP"),
			"",
			"Arrows or h/j/k/l  Move between controls",
			"Tab / Shift+Tab    Move forward / backward",
			"Enter              Select the focused control",
			"Esc         Return to commands",
			"q           Quit dgs",
		)
	}
	workspace := lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Top, content)
	if m.stage == setupStage {
		workspace = overlay.PlaceAt(workspace, pageactions.View(pageactions.Config{
			Next: &pageactions.Action{Destination: "Parameters"},
		}, m.width), 0, max(0, m.height-4), m.width, m.height)
	}
	if m.picking {
		return overlay.Place(workspace, m.pickerView(), m.width, m.height)
	}
	return workspace
}

func (m importModel) resultView() string {
	if m.width < 80 || m.height < 16 {
		content := lipgloss.JoinVertical(
			lipgloss.Left,
			importStepStyle.Render("RESULT  ·  PHOTO IMPORT"),
			importHeadingStyle.Render("More space required"),
			importNoteStyle.Render("Use at least 80 columns and 16 workspace rows for the landscape result view."),
		)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
	}
	bytes := m.publishedBytes()
	headerContent := m.resultHeaderContent()
	header := fieldset.View("Import result", headerContent, m.width)

	lowerHeight := max(8, m.height-lipgloss.Height(header)-1)
	leftWidth, rightWidth := landscapeColumnWidths(m.width)
	filesFocused := m.resultFields.Current() == "result-files"
	actionsFocused := m.resultFields.Current() == "result-actions"
	results := m.resultList
	results.SetSize(rightWidth-4, lowerHeight-3)
	leftContent := importNoteStyle.Render(fmt.Sprintf("%d verified files · %s", len(m.processing.verified), formatBytes(bytes))) + "\n" +
		results.View(filesFocused, importSectionStyle, importNoteStyle)
	filesPane := fieldset.ViewFocused("Verified files", leftContent, rightWidth, filesFocused)

	integrity := strings.Join([]string{
		importSectionStyle.Render("INTEGRITY"),
		"✓ Source stream hashed",
		"✓ Destination read back independently",
		"✓ SHA-256 digests matched",
		"✓ Final names published after verification",
		"",
		importSectionStyle.Render("TRANSFER"),
		fmt.Sprintf("Workers       %d", len(m.processing.workers)),
		fmt.Sprintf("Verified      %d files", len(m.processing.verified)),
		fmt.Sprintf("Already here  %d files", m.processing.existing),
		fmt.Sprintf("Skipped       %d files", m.processing.skipped),
		fmt.Sprintf("Failed        %d files", m.processing.failed),
		"",
		importSectionStyle.Render("POST-PROCESSING"),
		m.postprocessSummary(),
	}, "\n")
	actions := m.controls.ViewFocusedWidth([]string{deleteStateID}, actionsFocused, leftWidth-4)
	cleanupNote := importNoteStyle.Render("Delete is the default. Retain state only for audit or diagnosis.")
	if !m.batchFinished() {
		cleanupNote = importNoteStyle.Render("State is retained by default so unfinished files can be retried.")
	}
	if m.actionNotice != "" {
		cleanupNote = importNoteStyle.Render(m.actionNotice)
	}
	cleanup := actions + "\n\n" + cleanupNote
	cleanupHeight := 5
	integrityHeight := max(5, lowerHeight-cleanupHeight-5)
	actionsPane := lipgloss.JoinVertical(
		lipgloss.Left,
		fieldset.View("Verification summary", fitContentHeight(integrity, integrityHeight-2, leftWidth-4), leftWidth),
		"",
		fieldset.ViewFocused("State file", fitContentHeight(cleanup, cleanupHeight-2, leftWidth-4), leftWidth, actionsFocused),
		pageactions.View(resultPageActions(), leftWidth),
	)
	view := lipgloss.JoinVertical(lipgloss.Left, header, "", lipgloss.JoinHorizontal(lipgloss.Top, filesPane, " ", actionsPane))
	if m.leaveConfirm {
		view = overlay.Place(view, m.leaveConfirmationView(), m.width, m.height)
	}
	if m.postprocessPrompt {
		view = overlay.Place(view, m.postprocessDialog.View(m.width), m.width, m.height)
	}
	return view
}

func (m importModel) postprocessView() string {
	state := "COMPLETE"
	note := m.postprocessSummary()
	if m.postprocess.running {
		state = "RUNNING"
		activity := string([]rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")[m.postprocess.pulse%10])
		progress := m.postprocess.progress
		note = activity + " " + progress.Phase
		if progress.Total > 0 {
			label := fmt.Sprintf(" %d/%d files", progress.Completed, progress.Total)
			note += "\n" + progressBar(float64(progress.Completed)/float64(progress.Total), max(8, m.width-lipgloss.Width(label)-7)) + label
		}
		if progress.Path != "" {
			note += "\n" + ansi.Truncate(plainName(filepath.Base(progress.Path)), max(1, m.width-4), "…")
		}
		note += fmt.Sprintf("\nDestination %d/%d: %s", m.postprocessTarget+1, len(m.destinationRoots()), ansi.Truncate(plainName(m.destinationRoots()[m.postprocessTarget]), max(1, m.width-24), "…"))
	}
	header := fieldset.View("Post-processing", strings.Join([]string{
		state + "  ·  ORGANIZE BY CAPTURE DATE",
		"Only files already verified and published by Processing are eligible.",
		note,
	}, "\n"), m.width)
	lines := make([]string, 0, len(m.postprocess.result.Files))
	for index, outcome := range m.postprocess.result.Files {
		mark := "–"
		text := filepath.Base(outcome.Original) + " · skipped"
		if outcome.Status == postprocess.Moved {
			mark, text = "✓", filepath.Base(outcome.Original)+" → "+outcome.Date+"/ · "+outcome.DateSource
		} else if outcome.Status == postprocess.Failed {
			mark, text = "!", filepath.Base(outcome.Original)+" · "+outcome.Error
		}
		lines = append(lines, fmt.Sprintf("%3d %s %s", index+1, mark, text))
	}
	if len(lines) == 0 {
		lines = append(lines, importNoteStyle.Render("No post-processing file results"))
	}
	bodyHeight := max(3, m.height-lipgloss.Height(header)-5)
	body := fieldset.View("Organization results", fitContentHeight(strings.Join(lines, "\n"), bodyHeight-2, m.width-4), m.width)
	view := lipgloss.JoinVertical(lipgloss.Left, header, "", body)
	if !m.postprocess.running {
		view = overlay.PlaceAt(view, pageactions.View(pageactions.Config{
			Prev: &pageactions.Action{Destination: "Processing"},
			Next: &pageactions.Action{Destination: "Result"},
		}, m.width), 0, max(0, m.height-4), m.width, m.height)
	}
	if m.postprocessPrompt {
		view = overlay.Place(view, m.postprocessDialog.View(m.width), m.width, m.height)
	}
	if m.leaveConfirm {
		view = overlay.Place(view, m.leaveConfirmationView(), m.width, m.height)
	}
	return view
}

func (m importModel) postprocessSummary() string {
	if m.postprocess.skipped {
		return "Skipped by parameter choice"
	}
	moved, failed, skipped := 0, 0, 0
	for _, outcome := range m.postprocess.result.Files {
		switch outcome.Status {
		case postprocess.Moved:
			moved++
		case postprocess.Failed:
			failed++
		case postprocess.Skipped:
			skipped++
		}
	}
	return fmt.Sprintf("Organized %d   Skipped %d   Failed %d", moved, skipped, failed)
}

func (m importModel) scanView() string {
	width := min(tui.DefaultContentWidth, max(24, m.width-4))
	barWidth := max(12, width-4)
	content := lipgloss.JoinVertical(
		lipgloss.Left,
		importStepStyle.Render("SCAN  ·  PHOTO IMPORT"),
		importHeadingStyle.Render("Reading source and destination"),
		importNoteStyle.Render("Collecting file names and counts. No files are being changed."),
		"",
		fmt.Sprintf("%-13s %s", "Source", ansi.Truncate(m.paths[sourceField], max(1, width-15), "…")),
		m.scanDestinationLines(width),
		"",
		scanProgressView(m.progress, barWidth),
		"",
		importNoteStyle.Render("Esc  Cancel scan"),
	)
	return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
}

func resultPageActions() pageactions.Config {
	return pageactions.Config{
		Prev: &pageactions.Action{Title: "↻ Again  r", Destination: "New import"},
		Next: &pageactions.Action{Title: "Quit  q", Destination: "Exit dgs"},
	}
}

func (m *importModel) restartImport() {
	width, height, paths, stateFilename := m.width, m.height, m.paths, m.stateFilename
	extra := append([]string(nil), m.extraDestinations...)
	fresh := newImportModelWithStateFile(stateFilename).(importModel)
	fresh.width, fresh.height, fresh.paths = width, height, paths
	fresh.controls.SetValue(sourceID, paths[sourceField])
	fresh.controls.SetValue(destinationID, paths[destinationField])
	fresh.extraDestinations = extra
	fresh.rebuildDirectoryControls()
	*m = fresh
}

func (m *importModel) cleanupResultState() bool {
	if !m.controls.Checked(deleteStateID) {
		return true
	}
	if len(m.extraDestinations) > 0 {
		return m.cleanupAllStates()
	}
	path := filepath.Join(expandHome(m.paths[destinationField]), m.stateFilename)
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		m.actionNotice = "Could not delete " + path + ": " + err.Error()
		return false
	}
	m.actionNotice = "Deleted " + path
	return true
}

// imported reports verified destination content, whether it was published by
// this run or found already present. A failed deletion still preserves a copy.
func imported(phase importer.Phase) bool {
	return phase == importer.PhaseComplete || phase == importer.PhaseSourceKept || phase == importer.PhaseAlreadyPresent
}

func (m importModel) publishedLine() string {
	line := fmt.Sprintf("Published %s   Skipped %d   Failed %d", formatBytes(m.publishedBytes()), m.processing.skipped, m.processing.failed)
	if m.processing.existing > 0 {
		line += fmt.Sprintf("   Already present %d", m.processing.existing)
	}
	if m.processing.conflicts > 0 {
		line += fmt.Sprintf("   Not imported (same name, different content) %d", m.processing.conflicts)
	}
	if m.processing.sourceKept > 0 {
		line += fmt.Sprintf("   Source kept %d", m.processing.sourceKept)
	}
	if m.processing.earlierKept > 0 {
		line += fmt.Sprintf("   Earlier batches source kept %d", m.processing.earlierKept)
	}
	return line
}

func (m importModel) publishedBytes() int64 {
	if len(m.extraDestinations) > 0 {
		var bytes int64
		for _, target := range m.targetResults {
			for _, file := range target.Files {
				if imported(file.Phase) && !file.Existing && file.Phase != importer.PhaseAlreadyPresent {
					bytes += file.Size
				}
			}
		}
		return bytes
	}
	var bytes int64
	for _, result := range m.processing.results {
		if imported(result.Phase) && !result.Existing && result.Phase != importer.PhaseAlreadyPresent {
			bytes += result.Size
		}
	}
	return bytes
}

func (m importModel) resultHeaderContent() string {
	return strings.Join([]string{
		"TRANSFER COMPLETE  ·  VERIFIED BEFORE PUBLISH",
		"Source       " + m.paths[sourceField],
		"Destinations " + strings.Join(m.destinationRoots(), ", "),
		fmt.Sprintf("%d/%d files passed Source and Destination SHA-256 comparison", len(m.processing.verified), len(m.processing.files)),
		m.publishedLine(),
		"Post-process " + m.postprocessSummary(),
	}, "\n")
}

func scanProgressView(percent float64, width int) string {
	width = max(8, width)
	filled := int(float64(width-2) * percent)
	bar := strings.Repeat("━", filled) + strings.Repeat("─", max(0, width-2-filled))
	return importSectionStyle.Render("▐"+bar) + importNoteStyle.Render("▌")
}

func (m importModel) processingView() string {
	if m.width < 80 || m.height < 16 {
		content := lipgloss.JoinVertical(
			lipgloss.Left,
			importStepStyle.Render("PROCESSING  ·  PHOTO IMPORT"),
			importHeadingStyle.Render("More space required"),
			importNoteStyle.Render("Use at least 80 columns and 16 workspace rows for the landscape processing view."),
		)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
	}
	total := len(m.processing.files)
	verified := len(m.processing.verified)
	percent := m.processingPercent()
	state := "RUNNING"
	if m.processing.paused {
		state = "PAUSED"
	}
	if m.processingComplete() {
		state = "COMPLETE"
	}
	progressInfo := fmt.Sprintf("%3d%% │ %d/%d files", percent, m.processedFileCount(), total)
	progressWidth := max(8, m.width-lipgloss.Width(progressInfo)-7)
	headerContent := strings.Join([]string{
		m.processingStateLine(state),
		fmt.Sprintf("Files %d/%d verified   Already present %d   Workers %d   Active %d   Pending %d   Skipped %d   Failed %d", verified, total, m.processing.existing, m.progressWorkerCount(), m.activeWorkerCount(), max(0, total-verified-m.processing.skipped-m.processing.failed-m.activeWorkerCount()), m.processing.skipped, m.processing.failed),
		progressBar(float64(percent)/100, progressWidth) + " " + progressInfo,
	}, "\n")
	header := fieldset.View("Import progress", headerContent, m.width)

	lowerHeight := max(8, m.height-lipgloss.Height(header)-1)
	leftWidth, rightWidth := landscapeColumnWidths(m.width)
	workers := fieldset.View("Workers", fitContentHeight(m.workerRows(rightWidth-4, lowerHeight-2), lowerHeight-2, rightWidth-4), rightWidth)
	leftTopHeight := max(4, lowerHeight/2)
	leftBottomHeight := max(4, lowerHeight-leftTopHeight-5)
	navigation := pageactions.Config{Prev: &pageactions.Action{Destination: "Parameters"}}
	if m.processingComplete() {
		navigation.Next = &pageactions.Action{Destination: m.afterProcessingDestination()}
	}
	queuePane := lipgloss.JoinVertical(
		lipgloss.Left,
		fieldset.View("Next files", fitContentHeight(m.pendingRows(leftWidth-4), leftTopHeight-2, leftWidth-4), leftWidth),
		"",
		fieldset.View("Recent results", fitContentHeight(m.recentRows(leftWidth-4, leftBottomHeight-2), leftBottomHeight-2, leftWidth-4), leftWidth),
		pageactions.View(navigation, leftWidth),
	)
	view := lipgloss.JoinVertical(lipgloss.Left, header, "", lipgloss.JoinHorizontal(lipgloss.Top, workers, " ", queuePane))
	if m.leaveConfirm {
		view = overlay.Place(view, m.leaveConfirmationView(), m.width, m.height)
	}
	return view
}

// processingStateLine heads Processing; while the incremental inventory is
// read and no file has finished, it says how far the listing has got.
func (m importModel) processingStateLine(state string) string {
	line := fmt.Sprintf("%s  ·  SHA-256 VERIFIED BEFORE PUBLISH", state)
	if m.processing.inventory > 0 && len(m.processing.finished) == 0 && !m.processingComplete() {
		line += fmt.Sprintf("  ·  destination inventory %s", fileCount(m.processing.inventory))
	}
	if len(m.extraDestinations) > 0 {
		line += fmt.Sprintf("  ·  %d destinations", len(m.destinationRoots()))
	}
	if total := len(m.processing.files); m.processing.moving && !m.processingComplete() && total > 0 && len(m.processing.finished) == total {
		// Every copy is final; sources are rechecked against every copy
		// before deletion, which reads them all again.
		line += fmt.Sprintf("  ·  checking copies before deleting sources %d/%d", m.processing.decided, total)
	}
	return line
}

func (m importModel) afterProcessingDestination() string {
	return "Post-processing"
}

func (m importModel) processedFileCount() int {
	if m.processing.complete && len(m.processing.results) > 0 {
		count := 0
		for _, result := range m.processing.results {
			if finalPhase(result.Phase) {
				count++
			}
		}
		return count
	}
	return len(m.processing.finished)
}

func (m importModel) processingPercent() int {
	total := len(m.processing.files)
	if total == 0 {
		return 100
	}
	return min(100, (m.processedFileCount()*100+total/2)/total)
}

func (m importModel) activeWorkerCount() int {
	active := make(map[int]bool)
	for _, worker := range m.processing.workers {
		if worker.phase != workerDone && worker.phase != workerIdle {
			active[worker.jobIndex] = true
		}
	}
	return len(active)
}

// progressWorkerCount counts whole-file workers, independently of destination count.
func (m importModel) progressWorkerCount() int {
	if len(m.targetProcessing) > 0 {
		return len(m.targetProcessing[0].workers)
	}
	return len(m.processing.workers)
}

func (m importModel) workerRows(width, height int) string {
	targets := max(1, len(m.targetProcessing))
	count := m.progressWorkerCount()
	if height <= 0 || count == 0 {
		return ""
	}
	p := importProgress{targets: targets, slots: make([][]importer.Event, count)}
	for worker := range count {
		p.slots[worker] = make([]importer.Event, targets)
		for target := range targets {
			workers := m.processing.workers
			if len(m.targetProcessing) > 0 {
				workers = m.targetProcessing[target].workers
			}
			if worker < len(workers) {
				p.slots[worker][target] = workers[worker].event
			}
		}
	}
	// Scroll whole worker groups so every destination stays beside its file.
	visible := height / targets
	if count*targets > height {
		visible = max(0, (height-2)/targets)
	}
	offset := min(max(0, count-visible), max(0, m.processing.workerOffset))
	room := height
	lines := make([]string, 0, height)
	if offset > 0 {
		lines = append(lines, fitProgressLine("↑ more workers", width))
		room--
	}
	visible = min(visible, max(0, room/targets))
	end := min(count, offset+visible)
	nameWidth := min(28, max(8, width-64))
	for worker := offset; worker < end; worker++ {
		for target, event := range p.slots[worker] {
			lines = append(lines, fitProgressLine(p.row(worker, target, event, nameWidth, width), width))
		}
	}
	if end < count && len(lines) < height {
		lines = append(lines, fitProgressLine("↓ more workers", width))
	}
	return strings.Join(lines, "\n")
}

func (m importModel) leaveConfirmationView() string {
	return m.leaveDialog.View(m.width)
}

func (m *importModel) beginLeaveConfirmation(exits bool) {
	m.leaveWasPaused = m.processing.paused
	if !m.processing.paused && !m.processingComplete() {
		m.processing.paused = true
		m.transferController.Pause()
	}
	m.leaveConfirm = true
	m.leaveExits = exits
	m.leaveDialog = m.newLeaveDialog()
}

func (m importModel) newLeaveDialog() confirm.Model {
	if m.stage == resultStage {
		detail := "The import-state file will be retained."
		if m.controls.Checked(deleteStateID) {
			detail = "The selected " + m.stateFilename + " file will be deleted before exit."
		}
		return confirm.New(confirm.Config{
			Title:        "EXIT DGS?",
			Message:      "The verified import is complete.",
			Detail:       detail,
			ConfirmLabel: "Yes",
			CancelLabel:  "No",
		})
	}
	title := "RETURN TO PARAMETERS?"
	message := "Processing will stop at its current state."
	if m.leaveExits {
		title = "EXIT DGS?"
		message = "Processing will stop before the application exits."
	}
	return confirm.New(confirm.Config{
		Title:        title,
		Message:      message,
		Detail:       "Verified files stay published; the current partial file stays unpublished.",
		ConfirmLabel: "Yes",
		CancelLabel:  "No",
	})
}

func (m importModel) pendingRows(width int) string {
	active := make(map[int]struct{}, len(m.processing.workers))
	for _, worker := range m.processing.workers {
		if worker.jobIndex >= 0 {
			active[worker.jobIndex] = struct{}{}
		}
	}
	lines := make([]string, 0, len(m.processing.files))
	for index := range m.processing.files {
		if _, done := m.processing.finished[index]; done {
			continue
		}
		if _, running := active[index]; running {
			continue
		}
		lines = append(lines, fmt.Sprintf("%3d  %s", index+1, ansi.Truncate(filepath.Base(m.processing.files[index].path), max(1, width-5), "...")))
	}
	if len(lines) == 0 {
		return importNoteStyle.Render("No pending files")
	}
	return strings.Join(lines, "\n")
}

func (m importModel) recentRows(width, limit int) string {
	if len(m.processing.verified) == 0 {
		return importNoteStyle.Render("Waiting for verification")
	}
	start := max(0, len(m.processing.verified)-max(1, limit))
	lines := make([]string, 0, len(m.processing.verified)-start)
	for index := len(m.processing.verified) - 1; index >= start; index-- {
		lines = append(lines, "OK  "+ansi.Truncate(filepath.Base(m.processing.verified[index].path), max(1, width-4), "..."))
	}
	return strings.Join(lines, "\n")
}

func (m importModel) pickerView() string {
	width, height := m.modalSize()
	label := "FILE EXPLORER · SOURCE"
	if m.pickerFor == destinationField {
		label = "FILE EXPLORER · DESTINATION"
	}
	filter := importFilterStyle.Render(m.picker.FilterLabel())
	headerWidth := max(1, width-4)
	label = ansi.Truncate(label, max(1, headerWidth-lipgloss.Width(filter)-1), "…")
	header := importTitleStyle.Render(label) +
		strings.Repeat(" ", max(1, headerWidth-lipgloss.Width(label)-lipgloss.Width(filter))) +
		filter
	selected := ansi.Truncate(displayPath(m.picker.SelectedPath()), max(1, width-4), "…")
	if notice := m.picker.Notice(); notice != "" {
		selected = ansi.Truncate(notice, max(1, width-4), "…")
	}
	if m.actionNotice != "" {
		selected = ansi.Truncate(m.actionNotice, max(1, width-4), "…")
	}
	body := lipgloss.JoinVertical(
		lipgloss.Left,
		header,
		importNoteStyle.Render(selected),
		"",
		m.picker.View(),
		importNoteStyle.Render(m.picker.Hint()),
	)
	return importModalStyle.Width(width - 2).Height(height - 2).MaxWidth(width).MaxHeight(height).Render(body)
}

func (m importModel) setupView() string {
	contentWidth := min(tui.DefaultContentWidth, max(24, m.width-4))
	heading := "Choose directories"
	if len(m.profileNames) > 0 {
		heading = "Choose a profile or directories"
	}
	header := lipgloss.JoinVertical(
		lipgloss.Left,
		importStepStyle.Render("SETUP  ·  PHOTO IMPORT"),
		importHeadingStyle.Render(heading),
		importNoteStyle.Render("Select the source and destinations below. Each destination receives a complete copy."),
	)
	buttons, _, _ := m.directoryButtons(contentWidth - 4)
	directoryControls := "\n" + m.controls.View(m.directoryPathIDs()) + "\n\n" + buttons + "\n"
	parts := []string{header, "", ""}
	if len(m.profileNames) > 0 {
		parts = append(parts, fieldset.View("Profiles", m.profilesView(contentWidth-4), contentWidth))
	}
	content := lipgloss.JoinVertical(lipgloss.Left, append(parts, fieldset.View("Directories", directoryControls, contentWidth))...)
	availableHeight := max(1, m.height-4)
	if lipgloss.Height(content) > availableHeight {
		content = importNoteStyle.Render(fmt.Sprintf("Use at least %d workspace rows for the directory controls.", lipgloss.Height(content)+4))
	}
	return lipgloss.Place(contentWidth, availableHeight, lipgloss.Left, lipgloss.Center, content)
}

func (m importModel) parameterView() string {
	if m.width < 140 {
		content := lipgloss.JoinVertical(
			lipgloss.Left,
			importStepStyle.Render("PARAMETERS  ·  PHOTO IMPORT"),
			importHeadingStyle.Render("More width required"),
			importNoteStyle.Render(ansi.Truncate("Widen the terminal to at least 140 columns for the four parameter columns.", max(1, m.width-4), "…")),
		)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
	}
	layout := m.parameterLayout()
	leftWidth, middleWidth, trailingWidth := layout.leftWidth, layout.middleWidth, layout.trailingWidth
	requiredHeight := max(10, lipgloss.Height(m.parametersView(leftWidth-4, false))+2) + 1 + lipgloss.Height(m.importSummaryView(leftWidth-4)) + 2
	if m.height < requiredHeight {
		content := lipgloss.JoinVertical(lipgloss.Left,
			importStepStyle.Render("PARAMETERS  ·  PHOTO IMPORT"),
			importHeadingStyle.Render("More height required"),
			importNoteStyle.Render(fmt.Sprintf("Use at least %d workspace rows to show parameters and the import summary.", requiredHeight)),
		)
		return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
	}
	sourceFocused := m.parameterFields.Current() == "source-results"
	destinationFocused := m.parameterFields.Current() == "destination-results"
	parametersFocused := m.parameterFields.Current() == "parameters"
	summaryFocused := m.parameterFields.Current() == "summary"
	jpegFocused := m.parameterFields.Current() == "jpeg-only-results"
	rawFocused := m.parameterFields.Current() == "raw-only-results"
	sourceList, destinationList, jpegList, rawList := m.sourceList, m.destinationList, m.jpegOnlyList, m.rawOnlyList
	sourceList.SetSize(middleWidth-4, max(1, m.height-4))
	destinationList.SetSize(middleWidth-4, max(1, m.height-4))
	jpegList.SetSize(trailingWidth-4, max(1, layout.exceptionHeight-4))
	rawList.SetSize(trailingWidth-4, max(1, layout.exceptionHeight-4))
	inventory := func(legend, root string, files []scannedFile, list scrolllist.Model, focused bool, width, height int) string {
		content := directoryRootLine(root, width-4) + "\n" + importNoteStyle.Render(inventorySummary(files)) + "\n" + list.View(focused, importSectionStyle, importNoteStyle)
		return fieldset.ViewFocused(legend, fitContentHeight(content, height-2, width-4), width, focused)
	}
	sourcePane := inventory("Source files", m.paths[sourceField], m.filteredSource(), sourceList, sourceFocused, middleWidth, m.height)
	destinationPane := inventory(m.destinationInventoryTitle(), m.selectedDestination(), m.scan.destination, destinationList, destinationFocused, middleWidth, m.height)
	exceptionPane := lipgloss.JoinVertical(lipgloss.Left,
		inventory("JPG only · no RAW", m.paths[sourceField], m.orphanFiles(mediaJPEG), jpegList, jpegFocused, trailingWidth, layout.exceptionHeight),
		"",
		inventory("RAW only · no JPG", m.paths[sourceField], m.orphanFiles(mediaRAW), rawList, rawFocused, trailingWidth, layout.exceptionHeight),
		pageactions.View(pageactions.Config{
			Prev: &pageactions.Action{Destination: "Directories"},
			Next: &pageactions.Action{Destination: "Processing"},
		}, trailingWidth),
	)
	summaryContent := m.importSummaryView(leftWidth - 4)
	parameterHeight := layout.parameterHeight
	parameterContent := m.parametersView(leftWidth-4, parametersFocused)
	parameterContent = fitContentHeight(parameterContent, parameterHeight-2, leftWidth-4)
	controlsPane := lipgloss.JoinVertical(
		lipgloss.Left,
		fieldset.ViewFocused("Parameters", parameterContent, leftWidth, parametersFocused),
		"",
		fieldset.ViewFocused("Import summary", summaryContent, leftWidth, summaryFocused),
	)
	view := lipgloss.JoinHorizontal(lipgloss.Top, controlsPane, " ", sourcePane, " ", destinationPane, " ", exceptionPane)
	if m.menu.IsOpen() {
		x, y := m.menu.Position()
		view = overlay.PlaceAt(view, m.menu.View(), x, y, m.width, m.height)
	}
	return view
}

type parameterLayout struct {
	leftWidth, middleWidth, trailingWidth int
	parameterHeight, summaryHeight        int
	exceptionHeight                       int
}

func (m importModel) parameterLayout() parameterLayout {
	usable := max(4, m.width-3)
	leftWidth := min(40, max(36, usable/5))
	trailingWidth := min(40, max(36, usable/5))
	middleWidth := max(1, (usable-leftWidth-trailingWidth)/2)
	leftWidth += usable - leftWidth - trailingWidth - 2*middleWidth
	parameterHeight := min(max(10, lipgloss.Height(m.parametersView(leftWidth-4, false))+2), max(3, m.height-4))
	summaryHeight := max(3, m.height-parameterHeight-1)
	actionsHeight := 4
	exceptionHeight := max(3, (m.height-actionsHeight-1)/2)
	return parameterLayout{
		leftWidth: leftWidth, middleWidth: middleWidth, trailingWidth: trailingWidth,
		parameterHeight: parameterHeight, summaryHeight: summaryHeight,
		exceptionHeight: exceptionHeight,
	}
}

func landscapeColumnWidths(width int) (int, int) {
	usable := max(2, width-1)
	left := min(90, max(1, usable/3))
	return left, max(1, usable-left)
}

func directoryRootLine(path string, width int) string {
	return importNoteStyle.Render(ansi.Truncate("Root  "+path, max(1, width), "…"))
}

func (m importModel) importSummaryView(width int) string {
	plan := m.buildPlan()
	action := strings.ToUpper(plan.operation[:1]) + plan.operation[1:]
	lines := []string{
		fmt.Sprintf("Eligible       %s", fileCount(plan.eligible)),
		fmt.Sprintf("Duplicates     %s", fileCount(plan.duplicates)),
		fmt.Sprintf("Skipped        %s", fileCount(plan.skipped)),
		fmt.Sprintf("Will %-9s %s", strings.ToLower(action), fileCount(plan.processed)),
		fmt.Sprintf("Workers        %d", max(1, m.controls.IntValue(parallelID))),
	}
	if len(m.extraDestinations) > 0 {
		lines = append(lines, fmt.Sprintf("Destinations   %d (inventory %d)", len(m.destinationRoots()), m.selectedTarget+1))
	}
	if m.controls.Checked(incrementalID) {
		var bytes int64
		for _, file := range m.filteredSource() {
			bytes += file.size
		}
		lines = []string{
			fmt.Sprintf("Eligible       %s", fileCount(plan.eligible)),
			fmt.Sprintf("Source bytes   %s", formatBytes(bytes)),
			fmt.Sprintf("Name conflicts %s", fileCount(plan.duplicates)),
			fmt.Sprintf("To check       %s", fileCount(plan.checks)),
			"Copy count after content checks",
			fmt.Sprintf("Workers        %d", max(1, m.controls.IntValue(parallelID))),
		}
	}
	// Scan problems stay on screen, not only in a notice that can scroll away:
	// an unreadable Source folder means the counts above are not the card.
	line := func(label string, items []string) {
		if len(items) > 0 {
			lines = append(lines, ansi.Truncate(fmt.Sprintf("%-14s %d · %s", label, len(items), items[0]), max(1, width), "…"))
		}
	}
	if m.scan.destinationMissing {
		lines = append(lines, ansi.Truncate("New folder     Destination does not exist and will be created; check its disk is mounted", max(1, width), "…"))
	}
	line("Unreadable", m.scan.sourceErrors)
	line("Not scanned", m.scan.sourceSkipped)
	line("Dest. errors", m.scan.destinationErrors)
	line("Dest. omitted", m.scan.destinationSkipped)
	return strings.Join(lines, "\n")
}

func (m importModel) buildPlan() importPlan {
	destinationPaths := make(map[string]struct{}, len(m.scan.destination))
	destinationSizes := make(map[int64]struct{}, len(m.scan.destination))
	for _, file := range m.scan.destination {
		destinationPaths[strings.ToLower(file.path)] = struct{}{}
		destinationSizes[file.size] = struct{}{}
	}
	plan := importPlan{operation: strings.ToLower(m.controls.Value(operationID))}
	for _, file := range m.filteredSource() {
		plan.eligible++
		if _, exists := destinationSizes[file.size]; exists {
			plan.checks++
		}
		if _, exists := destinationPaths[strings.ToLower(file.path)]; exists {
			plan.duplicates++
		}
	}
	plan.processed = plan.eligible
	if m.controls.Checked(incrementalID) {
		plan.incremental = true
		return plan
	}
	if m.controls.Value(duplicatesID) == "Skip" {
		plan.skipped = plan.duplicates
		plan.processed -= plan.skipped
	}
	return plan
}

func fileCount(count int) string {
	if count == 1 {
		return "1 file"
	}
	return fmt.Sprintf("%d files", count)
}

func inventorySummary(files []scannedFile) string {
	var bytes int64
	for _, file := range files {
		bytes += file.size
	}
	return fileCount(len(files)) + " · " + formatBytes(bytes)
}

func formatBytes(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	if bytes < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	}
	if bytes < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	}
	return fmt.Sprintf("%.1f GB", float64(bytes)/(1024*1024*1024))
}

func (m importModel) parametersView(width int, focused bool) string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		importSectionStyle.Render("IMPORT"),
		m.controls.ViewFocusedWidth(parameterIDs, focused, width),
	)
}

func fitContentHeight(content string, height, width int) string {
	height = max(1, height)
	lines := strings.Split(content, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, strings.Repeat(" ", max(0, width)))
	}
	return strings.Join(lines, "\n")
}

func (m importModel) Status() tui.Status {
	if m.leaveConfirm {
		left := "CONFIRM · RETURN"
		if m.leaveExits {
			left = "CONFIRM · EXIT"
		}
		return m.withWorkflow(tui.Status{Left: left, Right: "tab Switch  ↵ Select  esc Continue"})
	}
	if m.stage == scanStage {
		return m.withWorkflow(tui.Status{Left: "SCAN · READING", Right: "esc Cancel"})
	}
	if m.stage == processingStage {
		left := "PROCESSING · RUNNING"
		right := "p Pause  ↑↓ Workers  esc Back  q Quit"
		if m.processing.paused {
			left = "PROCESSING · PAUSED"
			right = "p Resume  ↑↓ Workers  esc Back  q Quit"
		}
		if m.processingComplete() {
			left = "PROCESSING · COMPLETE"
			right = "n Next  ↑↓ Workers  esc Back  q Quit"
		}
		return m.withWorkflow(tui.Status{Left: left, Right: right})
	}
	if m.stage == postprocessStage {
		left := "POST-PROCESSING · COMPLETE"
		right := "n Next  esc Prev  q Quit"
		if m.postprocess.running {
			left, right = "POST-PROCESSING · RUNNING", ""
		} else if m.postprocess.skipped {
			left = "POST-PROCESSING · SKIPPED"
		}
		return m.withWorkflow(tui.Status{Left: left, Right: right})
	}
	if m.stage == resultStage {
		return m.withWorkflow(tui.Status{Left: "RESULT · VERIFIED", Right: "r Again  ↑↓ Browse  alt+h/l Focus  q Quit"})
	}
	if m.picking {
		if m.picker.HasDialog() {
			return m.withWorkflow(tui.Status{Left: "BROWSE"})
		}
		return m.withWorkflow(tui.Status{
			Left:  "BROWSE",
			Right: m.picker.Hint(),
		})
	}
	if m.help {
		return m.withWorkflow(tui.Status{Left: "HELP", Right: "? Close  esc Commands  q Quit"})
	}
	if m.controls.IsActive() {
		if m.controls.CapturesText() {
			return m.withWorkflow(tui.Status{Left: "EDIT", Right: "↵ Apply  esc Cancel"})
		}
		return m.withWorkflow(tui.Status{Left: "SELECT", Right: "↑↓ Choose  ↵ Apply  esc Cancel"})
	}
	if m.stage == parameterStage {
		left, right := "PARAMETERS", "n Next  r Refresh  [/] Dest  space Preview  alt+hjkl Focus  esc Back"
		if m.activeProfile != "" {
			left += " · " + m.activeProfile
		}
		if m.controls.Checked(checkRenameID) {
			left += " · CHECK-RENAME"
		}
		if m.refreshing {
			left = "PARAMETERS · REFRESHING"
		} else if m.actionNotice != "" {
			right = m.actionNotice
		}
		return m.withWorkflow(tui.Status{Left: left, Right: right})
	}
	if m.stage == setupStage && m.profileFocus {
		return m.withWorkflow(tui.Status{Left: "READY · PROFILE", Right: "↑↓ Profile  ↵ Scan  tab Directories  ? Help"})
	}
	return m.withWorkflow(tui.Status{
		Left:  "READY",
		Right: "↵ Select  n Next  ↑↓ Move  ? Help",
	})
}

func (m importModel) withWorkflow(status tui.Status) tui.Status {
	current := 0
	switch m.stage {
	case scanStage, parameterStage:
		current = 1
	case processingStage:
		current = 2
	case postprocessStage:
		current = 3
	case resultStage:
		current = 4
	}
	status.Center = stepper.View([]string{"Directories", "Parameters", "Processing", "Post-processing", "Result"}, current, max(1, m.width*56/100))
	return status
}

// CapturesShellKey keeps Esc inside the temporary picker so it cancels the
// picker instead of leaving Photo Import.
func (m importModel) CapturesShellKey(key string) bool {
	if m.leaveConfirm || m.stage == processingStage || m.stage == postprocessStage {
		return key == "esc" || key == "q" || key == "ctrl+c"
	}
	if m.stage == resultStage {
		return key == "esc" || key == "q" || key == "ctrl+c"
	}
	if m.menu.IsOpen() {
		return key == "esc" || key == "q"
	}
	if m.stage == scanStage || m.stage == parameterStage {
		return key == "esc"
	}
	if m.picking {
		return key == "esc" || (key == "q" && m.picker.CapturesText())
	}
	return m.controls.IsActive() && (key == "esc" || (key == "q" && m.controls.CapturesText()))
}

func (m importModel) CommandPath() []string {
	switch m.stage {
	case scanStage, parameterStage:
		return []string{"scan"}
	case processingStage:
		return []string{"processing"}
	case postprocessStage:
		return []string{"post-processing"}
	case resultStage:
		return []string{"result"}
	default:
		return []string{"setup"}
	}
}
