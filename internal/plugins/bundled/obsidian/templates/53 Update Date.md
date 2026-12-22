<%*
/**
 * Update `date` in this note's frontmatter.
 *
 * Which format is written:
 *   It was ISO            -> write ISO
 *   It was a day only     -> write YYYY-MM-DD; a log's date is only a calendar day
 *   The input has a time  -> write ISO; a time given is wanted and must not be dropped silently
 *   There was none        -> ask once
 *
 * "Now" carries the current time to the second, "today" is midnight. Only that choice, and a date
 * typed without a time, give `T00:00:00`: the input itself had no such precision, nothing here
 * erased it.
 *
 * Only `date` changes, never `createdAt`: when a note was created is a fact, not to be rewritten later.
 * Writes only frontmatter, never the body or tags.
 */

// Templater replaces the selection with the template's output; updating properties must not touch the body, so output the selection as is.
tR = tp.file.selection();

const ISO = "YYYY-MM-DDTHH:mm:ssZ";
const DATE_ONLY = "YYYY-MM-DD";
const TIME_ONLY = "HH:mm";
// The format for typing by hand without Modal forms: short, easy to edit, and parseDateInput accepts it.
const EDIT = "YYYY-MM-DD HH:mm";
const dateOnlyPattern = /^\d{4}-\d{2}-\d{2}$/;

const file = app.workspace.getActiveFile();
if (!file) {
    new tp.obsidian.Notice("No active note found.");
    return;
}

/**
 * Read the source text rather than metadataCache: `date` is registered as datetime in types.json,
 * so the cache may already hold a Date object, which tells neither how it was written nor whether
 * it was parsed as local time or UTC. The source text is certain.
 */
const content = await app.vault.read(file);
const frontmatterText = content.match(/^---\n([\s\S]*?)\n---/)?.[1] ?? "";
const existingText = (frontmatterText.match(/^date:\s*(.*)$/m)?.[1] ?? "")
    .trim()
    .replace(/^['"]|['"]$/g, "");

/**
 * parseDateInput does not accept a full ISO string, so try that here first.
 * parseZone keeps the original offset instead of silently converting to local time.
 */
const parseValue = (text) => {
    const value = String(text ?? "").trim();
    if (!value) return null;

    const iso = moment.parseZone(value, moment.ISO_8601, true);
    if (iso.isValid()) return { date: iso, hasTime: true };

    return tp.user.parseDateInput(moment, value);
};

const existing = parseValue(existingText);

/**
 * Modal forms has native date and time pickers, much better than editing an ISO string.
 * An empty time means a day only, which matches the distinction made here between having a time and not.
 */
const askWithForm = async (api) => {
    const values = {
        date: (existing?.date ?? moment()).format(DATE_ONLY),
        time: existing?.hasTime ? existing.date.format(TIME_ONLY) : ""
    };

    const result = await api.openForm({
        title: "Update date",
        name: "update-date",
        fields: [
            {
                name: "date",
                label: "日期",
                description: "",
                isRequired: true,
                input: { type: "date" }
            },
            {
                name: "time",
                label: "时间",
                description: "留空表示只到日",
                isRequired: false,
                input: { type: "time" }
            }
        ]
    }, { values });

    if (result?.status !== "ok") return null;

    const data = result.getData();
    const date = String(data.date ?? "").trim();
    const time = String(data.time ?? "").trim();

    if (!date) return null;

    // When no field was changed, keep the original value, offset included.
    if (existing && date === values.date && time === values.time) return existing;

    return time
        ? { date: moment(`${date} ${time}`, EDIT), hasTime: true }
        : { date: moment(date, DATE_ONLY), hasTime: false };
};

// The fallback without Modal forms: prefill a short format to edit by hand.
const askWithPrompt = async () => {
    const prefill = existing
        ? existing.date.format(existing.hasTime ? EDIT : DATE_ONLY)
        : moment().format(EDIT);

    const input = await tp.system.prompt("日期或时间", prefill);
    if (input === null) return null;

    if (existing && input.trim() === prefill) return existing;

    const parsed = parseValue(input);
    if (!parsed) {
        new tp.obsidian.Notice(`Unrecognized date: ${input}`);
        return null;
    }

    return parsed;
};

// The two common choices need no typing; only a specified date has to be edited.
const source = await tp.system.suggester(
    ["现在", "今天", "指定日期或时间"],
    ["now", "today", "custom"],
    false,
    "日期怎么给"
);

if (!source) return;

let parsed;

if (source === "now") {
    parsed = { date: moment(), hasTime: true };
} else if (source === "today") {
    parsed = { date: moment(), hasTime: false };
} else {
    const api = app.plugins.plugins.modalforms?.api;
    parsed = api ? await askWithForm(api) : await askWithPrompt();
}

if (!parsed) return;

// Do not ask what can be inferred: an existing value keeps its form, and an input with a time must be ISO.
let useIso;

if (existingText) {
    useIso = !dateOnlyPattern.test(existingText);
} else if (parsed.hasTime) {
    useIso = true;
} else {
    const format = await tp.system.suggester(
        ["ISO 时间戳", "只到日"],
        [true, false],
        false,
        "写成哪种格式"
    );

    if (format === null || format === undefined) return;
    useIso = format;
}

const value = useIso
    ? (parsed.hasTime ? parsed.date : parsed.date.startOf("day")).format(ISO)
    : parsed.date.format(DATE_ONLY);

await app.fileManager.processFrontMatter(file, (properties) => {
    properties.date = value;
    tp.user.orderFrontmatter(properties);
});

new tp.obsidian.Notice(`date: ${value}`);
-%>
