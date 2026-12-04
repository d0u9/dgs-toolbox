package settings

import (
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/photoencode"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type Photo struct {
	Import PhotoImport `json:"import"`
	Encode PhotoEncode `json:"encode"`
}

type PhotoImport struct {
	StateFile string   `json:"state_file"`
	Source    string   `json:"source"`
	Dest      []string `json:"dest"`
	// Destination is the legacy single-target configuration. Prefer Dest.
	Destination string `json:"destination,omitempty"`
	// Profiles name sources and destinations used often, with their settings.
	Profiles map[string]PhotoImportProfile `json:"profiles,omitempty"`
}

// PhotoImportProfile is one named import. It has no move setting: deleting
// sources is always asked for at the time.
type PhotoImportProfile struct {
	Source      string   `json:"source"`
	Dest        []string `json:"dest"`
	Ext         []string `json:"ext,omitempty"`
	Duplicates  string   `json:"duplicates,omitempty"`
	Workers     int      `json:"workers,omitempty"`
	Incremental *bool    `json:"incremental,omitempty"`
	Organize    bool     `json:"organize,omitempty"`
	// AllowCheckRename opts the destinations into check-then-rename
	// publication where safe publication is unavailable, as on SMB.
	AllowCheckRename bool `json:"allow_check_rename,omitempty"`
}

// PhotoImportProfileNames lists the profiles in name order.
func (c View) PhotoImportProfileNames() []string {
	names := make([]string, 0, len(c.Photo.Import.Profiles))
	for name := range c.Photo.Import.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (c View) PhotoImportStateFile() string {
	if c.Photo.Import.StateFile == "" {
		return "_dgs-state"
	}
	return c.Photo.Import.StateFile
}

func (c View) PhotoImportPaths() (source string, destinations []string) {
	destinations = append([]string(nil), c.Photo.Import.Dest...)
	if c.Photo.Import.Dest == nil && c.Photo.Import.Destination != "" {
		destinations = []string{c.Photo.Import.Destination}
	}
	return c.Photo.Import.Source, destinations
}

var profileName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func checkPhoto(c *Photo) error {
	if c.Import.Dest != nil && c.Import.Destination != "" {
		return errors.New("import.dest and legacy import.destination cannot both be configured")
	}
	for i, root := range c.Import.Dest {
		if strings.TrimSpace(root) == "" {
			return fmt.Errorf("import.dest[%d] must not be empty", i)
		}
	}

	for name, profile := range c.Import.Profiles {
		if !profileName.MatchString(name) {
			return fmt.Errorf("import.profiles: %q is not a name of letters, digits, - and _", name)
		}
		where := "import.profiles." + name
		if strings.TrimSpace(profile.Source) == "" {
			return fmt.Errorf("%s.source is required", where)
		}
		if len(profile.Dest) == 0 {
			return fmt.Errorf("%s.dest needs at least one destination", where)
		}
		for i, root := range profile.Dest {
			if strings.TrimSpace(root) == "" {
				return fmt.Errorf("%s.dest[%d] must not be empty", where, i)
			}
		}
		if profile.Duplicates != "" && profile.Duplicates != "skip" && profile.Duplicates != "keep-both" {
			return fmt.Errorf("%s.duplicates must be skip or keep-both", where)
		}
		if profile.Workers < 0 || profile.Workers > 8 {
			return fmt.Errorf("%s.workers must be 1–8", where)
		}
	}
	if err := c.Encode.validate(); err != nil {
		return err
	}
	if err := config.ExpandAll(map[string]*string{"encode.source": &c.Encode.Source, "encode.destination": &c.Encode.Destination}); err != nil {
		return err
	}
	stateFile := View{Photo: *c}.PhotoImportStateFile()
	// A leading "." hides it; a leading "_" sorts it apart from the photos.
	if len(stateFile) < 2 || stateFile == ".." || filepath.Base(stateFile) != stateFile || !strings.ContainsAny(stateFile[:1], "._") {
		return fmt.Errorf("import.state_file must be a filename starting with . or _, got %q", stateFile)
	}
	return nil
}

// PhotoEncode provides initial values for each fresh Encode session.
type PhotoEncode struct {
	Background  string `json:"background"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Quality     int    `json:"quality"`
	MaxSide     int    `json:"max_side"`
	PPI         int    `json:"ppi"`
	Recursive   bool   `json:"recursive"`
	PreserveGPS bool   `json:"preserve_gps"`
	MaxPixels   int    `json:"max_pixels"`
}

func DefaultPhotoEncode() PhotoEncode {
	return PhotoEncode{Quality: photoencode.DefaultQuality, MaxSide: photoencode.DefaultSize, PPI: photoencode.DefaultPPI, MaxPixels: photoencode.DefaultMaxPixels, Background: photoencode.DefaultBackground}
}
func (c PhotoEncode) Options() photoencode.Options {
	return photoencode.Options{Quality: c.Quality, Size: c.MaxSide, PPI: c.PPI, Recursive: c.Recursive, PreserveGPS: c.PreserveGPS, MaxPixels: c.MaxPixels, Background: c.Background}
}
func (c PhotoEncode) validate() error {
	if err := c.Options().Validate(); err != nil {
		return fmt.Errorf("encode.%w", err)
	}
	return nil
}

// Part is the configuration descriptor declared by this app.
var Part = config.NewPart("photo", func() Photo {
	return Photo{Import: PhotoImport{StateFile: "_dgs-state"}, Encode: DefaultPhotoEncode()}
}, checkPhoto)

type View struct {
	config.Config
	Photo
}

func Of(global config.Config) View { return View{Config: global, Photo: Part.Get(global)} }

// Validate checks a constructed photo configuration.
func Validate(value Photo) error { return checkPhoto(&value) }
