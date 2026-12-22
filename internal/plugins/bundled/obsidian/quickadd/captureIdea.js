/**
 * QuickAdd: record an idea straight into the idea list under Writing.
 *
 * Ideas do not go in the log: spread over dozens of logs they cannot be read at once, while
 * this list is one continuous run, newest day first.
 *
 * When today's `# YYYY-MM-DD` section exists, add the idea at the top of its list;
 * otherwise start a new section at the top of the file.
 */

const TARGET_PATH = "Idea note path";
const LIB_FOLDER = "Lib folder";
const DEFAULT_LIB = "{{dgs:public}}";
const DATE_ONLY = "YYYY-MM-DD";
// Follows the device; the offset is written in hours, like +10 (see 00 Public/formatOffset.js).
const TIME = "HH:mm:ss";

// Only top-level numbered items count as entries; indented children are not numbered.
const NUMBERED = /^\d+[.)]\s+/;
// Details are indented one level, the same shape as the three detail lines of a quick note.
const INDENT = "    ";

module.exports = {
	entry: start,
	settings: {
		name: "Idea",
		author: "Douglas",
		options: {
			[TARGET_PATH]: {
				type: "text",
				defaultValue: "32 Writing/01 Thoughts/01 Ideas.md",
				placeholder: "32 Writing/01 Thoughts/01 Ideas.md",
				description: "想法记到哪个文件",
			},
			[LIB_FOLDER]: {
				type: "text",
				defaultValue: DEFAULT_LIB,
				placeholder: DEFAULT_LIB,
				description: "共享实现所在目录，位置从这里查",
			},
		},
	},
};

async function start(params, settings) {
	const { Notice, TFile, normalizePath } = params.obsidian;

	const idea = await resolveText(params);
	if (!idea) return;

	const path = normalizePath(
		String(settings?.[TARGET_PATH] ?? "").trim() ||
			"32 Writing/01 Thoughts/01 Thought Clues.md",
	);
	const heading = `# ${moment().format(DATE_ONLY)}`;
	const file = params.app.vault.getAbstractFileByPath(path);

	if (!(file instanceof TFile)) {
		new Notice(`QuickAdd: ${path} 不存在`);
		return;
	}

	// A place can prompt an idea, so record time and place too. Without a place, keep only the time.
	const libFolder = String(settings?.[LIB_FOLDER] ?? "").trim() || DEFAULT_LIB;
	const tp = await loadTp(params, libFolder);
	const now = moment();
	const place = await resolvePlace(tp);
	const time = `\`${now.format(TIME)} ${tp.user.formatOffset(now)}\``;
	const meta = [time, place].filter(Boolean).join(" · ");

	// The idea has a line of its own, with time and place indented below: on one line,
	// the prefix would bury the words that matter most.
	await params.app.vault.process(file, (content) =>
		addIdea(content, heading, `${idea}\n${INDENT}- ${meta}`),
	);

	new Notice(place ? `已记下：${place}` : "已记下这个想法");
}

async function resolveText(params) {
	// In a Macro the previous step may already have put the content in value; do not ask again.
	const preset = params.variables?.value;
	if (typeof preset === "string" && preset.trim()) return preset.trim();

	const typed = await params.quickAddApi.inputPrompt("想到了什么");
	return typeof typed === "string" ? typed.trim() : "";
}

/**
 * Take only the finest one or two levels of the place: what matters is where it was, and all four take too much room.
 */
async function resolvePlace(tp) {
	try {
		const location = await tp.user.getLocation(tp, tp.user.requestJson);

		return [location?.locality, location?.city]
			.filter(Boolean)
			.filter((value, index, all) => all.indexOf(value) === index)
			.join(", ")
			|| location?.region
			|| location?.country
			|| "";
	} catch (error) {
		console.warn("Location lookup failed:", error);
		return "";
	}
}

/**
 * Load only quickAddShim by hand; it loads the rest.
 */
async function loadTp(params, libFolder) {
	const path = `${libFolder}/quickAddShim.js`;
	const code = await params.app.vault.adapter.read(path);
	const module = { exports: {} };

	new Function("module", "exports", "require", `${code}\n//# sourceURL=${path}`)(
		module,
		module.exports,
		typeof require === "function" ? require : undefined,
	);

	return module.exports(params, libFolder);
}

function addIdea(content, heading, idea) {
	// The frontmatter and introductory callout at the top are not content; a new section goes below them.
	const { preamble, body } = splitPreamble(content);
	const lines = body.split("\n");
	const first = lines.findIndex((line) => line.trim());
	const join = (value) => (preamble ? `${preamble}\n\n${value}` : value);

	// Today has no section yet: start one at the top of the body.
	if (first === -1 || lines[first].trim() !== heading) {
		const rest = body.replace(/^\s*/, "");
		return join(
			rest ? `${heading}\n\n1. ${idea}\n\n${rest}` : `${heading}\n\n1. ${idea}\n`,
		);
	}

	// The section runs to the next # heading
	let end = lines.length;
	for (let i = first + 1; i < lines.length; i += 1) {
		if (/^#{1,6}\s+/.test(lines[i])) {
			end = i;
			break;
		}
	}

	const section = lines.slice(first + 1, end);

	// Blank lines at the start stay under the heading; the new entry goes after them, before existing ones.
	let start = 0;
	while (start < section.length && !section[start].trim()) start += 1;

	// The newest is on top, so renumber the top level after inserting (children stay as they are).
	const merged = renumber([`1. ${idea}`, ...section.slice(start)]);

	return join([
		...lines.slice(0, first + 1),
		...section.slice(0, start),
		...merged,
		...lines.slice(end),
	].join("\n"));
}

/**
 * Renumber the top level 1, 2, 3...; indented children and blank lines are kept as they are.
 */
function renumber(lines) {
	let index = 0;

	return lines.map((line) => {
		if (!NUMBERED.test(line)) return line;
		index += 1;
		return line.replace(NUMBERED, `${index}. `);
	});
}

/**
 * The leading frontmatter and the quote block right after it (lines starting with `>`) are introduction, not content.
 */
function splitPreamble(content) {
	const lines = content.split("\n");
	let index = 0;

	if (lines[0]?.trim() === "---") {
		const close = lines.findIndex((line, at) => at > 0 && line.trim() === "---");
		if (close !== -1) index = close + 1;
	}

	while (index < lines.length && !lines[index].trim()) index += 1;
	while (index < lines.length && lines[index].startsWith(">")) index += 1;

	let end = index;
	while (end > 0 && !lines[end - 1].trim()) end -= 1;

	return {
		preamble: lines.slice(0, end).join("\n"),
		// The blank line between introduction and body is added when joining; do not let it travel with the body.
		body: lines.slice(end).join("\n").replace(/^\n+/, ""),
	};
}
