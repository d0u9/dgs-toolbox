/**
 * QuickAdd: put coordinates on the clipboard, in the order the settings choose.
 *
 * The vault uses "latitude, longitude" everywhere: the coordinates property, body text and
 * what Apple Maps expects all have that order, so the default copies as is, without swapping.
 * "longitude, latitude" is for outside tools (some map APIs and GeoJSON put longitude first).
 *
 * Three ways to use it:
 *   Link       `[(latitude, longitude)](obsidian://quickadd?choice=Copy%20Coordinates&value-coordinates=...)`
 *   Selection  select text holding two numbers and run this command
 *   Cursor     select nothing: takes the cursor's line, or else this note's coordinates property
 */

const OUTPUT_ORDER = "Clipboard order";
const FRONTMATTER_KEY = "Frontmatter property";

// Latitude ends at ±90, so a number beyond 90 settles the order. With both within ±90, ask once.
const MAX_LATITUDE = 90;
const NUMBER = /-?\d+(?:\.\d+)?/g;

module.exports = {
	entry: start,
	settings: {
		name: "Copy Coordinates",
		author: "Douglas",
		options: {
			[OUTPUT_ORDER]: {
				type: "dropdown",
				defaultValue: "纬度, 经度",
				options: ["纬度, 经度", "经度, 纬度"],
				description: "复制进剪贴板的顺序。库里到处都是「纬度, 经度」",
			},
			[FRONTMATTER_KEY]: {
				type: "text",
				defaultValue: "coordinates",
				placeholder: "coordinates",
				description: "行里找不到坐标时，退回读这个属性",
			},
		},
	},
};

async function start(params, settings) {
	const { Notice } = params.obsidian;
	const lngFirst = String(settings?.[OUTPUT_ORDER] ?? "纬度, 经度").trim() === "经度, 纬度";
	const key = String(settings?.[FRONTMATTER_KEY] ?? "coordinates").trim() || "coordinates";

	const source = resolveSource(params, key);

	if (!source) {
		new Notice("没找到坐标：选中一段文字、把光标放到带坐标的行上，或者让本篇有 coordinates 属性");
		return;
	}

	const parsed = await parseCoordinates(params, source);
	if (!parsed) return;

	const value = lngFirst
		? `${parsed.longitude}, ${parsed.latitude}`
		: `${parsed.latitude}, ${parsed.longitude}`;

	await copy(value);
	new Notice(`已复制：${value}`);
}

/**
 * What a link passes comes first and has a known order (links we make are always "latitude, longitude").
 */
function resolveSource(params, key) {
	const fromUri = params.variables?.coordinates;
	if (typeof fromUri === "string" && fromUri.trim()) {
		return { text: fromUri, order: "lat-first" };
	}

	const editor = params.app.workspace.activeEditor?.editor;

	if (editor) {
		const selection = editor.getSelection();
		if (selection.trim() && hasTwoNumbers(selection)) {
			return { text: selection, order: "unknown" };
		}

		const line = editor.getLine(editor.getCursor().line);
		if (hasTwoNumbers(line)) return { text: line, order: "unknown" };
	}

	const file = params.app.workspace.getActiveFile();
	const frontmatter = file
		? params.app.metadataCache.getFileCache(file)?.frontmatter
		: null;
	const property = frontmatter?.[key];

	// Frontmatter always has one form ("latitude, longitude"), so there is nothing to guess.
	if (typeof property === "string" && hasTwoNumbers(property)) {
		return { text: property, order: "lat-first" };
	}

	return null;
}

const numbersIn = (text) => (String(text).match(NUMBER) ?? []).map(Number);

const hasTwoNumbers = (text) => numbersIn(text).length >= 2;

async function parseCoordinates(params, source) {
	const [first, second] = numbersIn(source.text);

	if (!Number.isFinite(first) || !Number.isFinite(second)) return null;

	if (source.order === "lat-first") {
		return { latitude: first, longitude: second };
	}

	if (source.order === "lng-first") {
		return { latitude: second, longitude: first };
	}

	// The one beyond ±90 can only be the longitude.
	if (Math.abs(first) > MAX_LATITUDE) return { latitude: second, longitude: first };
	if (Math.abs(second) > MAX_LATITUDE) return { latitude: first, longitude: second };

	const chosen = await params.quickAddApi.suggester(
		[`${first} 是纬度，${second} 是经度`, `${first} 是经度，${second} 是纬度`],
		["lat-first", "lng-first"],
	);

	if (!chosen) return null;

	return chosen === "lat-first"
		? { latitude: first, longitude: second }
		: { latitude: second, longitude: first };
}

async function copy(value) {
	try {
		await navigator.clipboard.writeText(value);
	} catch (error) {
		console.warn("navigator.clipboard failed, falling back to Electron:", error);
		// Mobile has no electron, and desktop sometimes refuses because the window lacks focus.
		const electron = typeof require === "function" ? require("electron") : null;
		const clipboard = electron?.clipboard ?? electron?.remote?.clipboard;
		if (!clipboard) throw error;
		clipboard.writeText(value);
	}
}
