<%*
/**
 * Insert an ISO 8601 timestamp at the cursor, in the same format as `createdAt` in frontmatter.
 * Inserts text only; changes no frontmatter and adds no tag.
 */

tR = "";

const ISO = "YYYY-MM-DDTHH:mm:ssZ";
const DATE_ONLY = "YYYY-MM-DD";

const mode = await tp.system.suggester(
    ["现在", "今天（只要日期）", "指定日期或时间"],
    ["now", "today", "custom"],
    false,
    "插入哪个"
);

if (!mode) return;

let value = "";

if (mode === "now") {
    value = moment().format(ISO);
} else if (mode === "today") {
    value = moment().format(DATE_ONLY);
} else {
    const input = await tp.system.prompt("日期或时间", moment().format(DATE_ONLY));
    if (input === null) return;

    const parsed = input.trim()
        ? tp.user.parseDateInput(moment, input)
        : null;

    if (!parsed) {
        new tp.obsidian.Notice(`Unrecognized date: ${input}`);
        return;
    }

    // Without a time in the input, do not invent 00:00:00; output it at the precision it had.
    value = parsed.hasTime
        ? parsed.date.format(ISO)
        : parsed.date.format(DATE_ONLY);
}

tR = value;
-%>
