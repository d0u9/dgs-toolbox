/**
 * QuickAdd: add one line to the quick-note section of the day's log.
 *
 * Unlike DGS Toolbox's Insert timeline entry, this looks up no location: only text and a time.
 * DGS Toolbox writes the entry: it renders the entry template (quick-note.md by default) through the
 * timeline engine, which also decides where in the section it goes, the same code as dgs capture.
 * The log's folder and name come from DGS Toolbox's Daily log settings.
 *
 * Without DGS Toolbox (not installed or not enabled) nothing is written and a notice says so: one format has one implementation.
 */

const LOG_HEADING = "Daily log heading";
const TEMPLATE = "Entry template";
const CREATE_IF_MISSING = "Create the daily log when missing";

module.exports = {
	entry: start,
	settings: {
		name: "Quick Note",
		author: "Douglas",
		options: {
			[LOG_HEADING]: {
				type: "text",
				defaultValue: "速记",
				placeholder: "速记",
				description: "写在哪个标题下（不含 # 号）",
			},
			[TEMPLATE]: {
				type: "text",
				defaultValue: "quick-note.md",
				placeholder: "quick-note.md",
				description: "条目模板，在 DGS Toolbox 的 Entry templates 文件夹里",
			},
			[CREATE_IF_MISSING]: {
				type: "toggle",
				defaultValue: true,
				description: "当天日志不存在时创建它",
			},
		},
	},
};

async function start(params, settings) {
	const { Notice } = params.obsidian;

	const api = params.app.plugins?.plugins?.["dgs-toolbox"]?.api;
	if (!api?.appendToDailyLog) {
		new Notice("Quick Note 需要 DGS Toolbox：请先安装并打开它");
		return;
	}

	const note = await resolveNoteText(params);
	if (!note) return;

	try {
		await api.appendToDailyLog({
			template: text(settings?.[TEMPLATE], "quick-note.md"),
			heading: text(settings?.[LOG_HEADING], "速记"),
			text: note,
			createIfMissing: settings?.[CREATE_IF_MISSING] !== false,
		});
	} catch (error) {
		console.error("Quick Note failed", error);
		new Notice(`没记下：${error?.message ?? String(error)}`, 10000);
		return;
	}
	new Notice("已记下");
}

async function resolveNoteText(params) {
	// In a Macro the previous step may already have put the content in value; do not ask again.
	const preset = params.variables?.value;
	if (typeof preset === "string" && preset.trim()) return preset.trim();

	const typed = await params.quickAddApi.inputPrompt("记点什么");
	return typeof typed === "string" ? typed.trim() : "";
}

const text = (value, fallback) => String(value ?? "").trim() || fallback;
