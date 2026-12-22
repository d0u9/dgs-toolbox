<%*
/**
 * Location and weather need the network, and waiting would make creation take seconds. A template writes
 * the whole file back when rendered, so anything appended to the body meanwhile (quick notes, places) is erased.
 *
 * So only empty properties are written here and the note appears at once; backfillLocationWeather fills them in
 * later with processFrontMatter, which changes only properties, never the body. Deliberately not awaited.
 *
 * What a log looks like is not written here: DGS Toolbox renders daily-note.md from the Entry templates
 * folder (or its own when absent) through the timeline engine, and dgs capture creates logs from the
 * same one, so whoever creates a log, its properties have the same order and form.
 */

// A log's file name is its date. When it is not (created from Untitled, for example),
// strict parsing fails; ask once then, or frontmatter would get Invalid date.
let date = moment(tp.file.title, "YYYY-MM-DD", true);

if (!date.isValid()) {
    date = tp.user.parseDateInput(moment, tp.file.title)?.date ?? date;
}

if (!date.isValid()) {
    const dateInput = await tp.system.prompt("Date", moment().format("YYYY-MM-DD"));
    const parsed = dateInput?.trim()
        ? tp.user.parseDateInput(moment, dateInput)
        : null;

    if (dateInput?.trim() && !parsed) {
        new tp.obsidian.Notice(`Unrecognized date: ${dateInput}. Using today.`);
    }

    date = parsed?.date ?? moment();
}

const api = app.plugins.plugins["dgs-toolbox"]?.api;
if (!api?.dailyNote) {
    new tp.obsidian.Notice("日志模板需要 DGS Toolbox：请先安装并打开它", 10000);
    return;
}
tR += await api.dailyNote(date);

// Not awaited: let the note appear first and fill in location and weather in the background.
// A log is about a whole day, so the temperature filled in is its high and low, not that of the moment it was created.
const folder = tp.file.folder(true);
tp.user.backfillLocationWeather(tp, `${folder}/${tp.file.title}.md`, {
    dailyTemperature: true,
    // The flag country tag is part of a log's structure; ordinary notes do not get one.
    countryTag: true,
    // Pass the moment itself, with its offset: what is looked up is that day in that place.
    date
});
-%>
