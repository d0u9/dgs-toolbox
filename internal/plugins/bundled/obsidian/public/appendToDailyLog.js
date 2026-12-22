/**
 * Append one entry under a heading of the day's log.
 *
 * When the log does not exist, Templater first builds one from the log template.
 * It creates the file, then renders the template into it asynchronously, so wait
 * for the heading before appending, or the render overwrites what was written.
 *
 * The caller gives `makeBlock(index)`, which returns one whole entry, possibly of
 * several lines; index is its number in the section, from 1 over a "1. 无" placeholder.
 *
 * options:
 *   date          a moment, which decides the day to write to
 *   logFolder     the folder the logs are in
 *   logFormat     file name format, as in Periodic Notes (a slash makes subfolders)
 *   heading       the heading to write under, without #; the template that builds
 *                 the log is not set here: Templater's folder templates own that
 *   createIfMissing
 *   quiet         optional; true shows no notice for a missing log, the caller does
 *   insert        optional, (content) => new content: the caller places the entry.
 *                 DGS Toolbox passes the timeline engine's section, the same code
 *                 dgs capture uses; without it, appendToSection here is used.
 */

// The log template looks up weather and location, which can take seconds; past this, write anyway.
const TEMPLATE_RENDER_TIMEOUT_MS = 10000;
const TEMPLATE_RENDER_POLL_MS = 200;
// Check again at these moments after appending, to cover a slow render landing late.
const VERIFY_DELAYS_MS = [1500, 4000, 8000];
// Limit on rewrites. Being overwritten every time means something else writes this file; do not fight it forever.
const MAX_REWRITES = 2;

// Only top-level list items count as entries; indented detail lines are not numbered.
const LIST_ITEM = /^(?:\d+[.)]|[-*+])\s+/;
// An empty section from the template is "1. 无"; the first real entry replaces it instead of following it.
const PLACEHOLDER = /^\s*(?:\d+[.)]|[-*+])?\s*(?:无|None|N\/A|-|—)\s*$/;

module.exports = async function appendToDailyLog(params, options, makeBlock) {

	const { Notice } = params.obsidian;
	const logPath = `${options.logFolder}/${options.date.format(options.logFormat)}.md`;

	const file = await resolveDailyLog(params, logPath, options);
	if (!file) {
		if (!options.quiet) new Notice(`QuickAdd: ${logPath} not found`);
		return false;
	}

	await params.app.vault.process(file, (content) => insertInto(content, options, makeBlock));

	// In case one more render was on its way and overwrote what was just written, write it again.
	await verifyAppend(params, file, options, makeBlock);

	return true;
}

/**
 * Watch the file for a while after appending.
 *
 * A template render writes the whole file back, so a late one erases what was just
 * appended. Waiting for the file to settle stops nearly all of these, but that wait
 * has a timeout, and what is written after it can still be overwritten without the
 * user seeing it. So look again at a few moments, rewrite what is gone, and **tell the user** what happened.
 */
async function verifyAppend(params, file, options, makeBlock) {
	const { Notice } = params.obsidian;
	const probe = makeBlock(1).split("\n")[0].replace(/^\s*(?:\d+[.)]|[-*+])\s+/, "");
	let rewrites = 0;

	for (const delay of VERIFY_DELAYS_MS) {
		await new Promise((resolve) => setTimeout(resolve, delay));

		if ((await params.app.vault.cachedRead(file)).includes(probe)) continue;

		if (rewrites >= MAX_REWRITES) {
			new Notice(
				`QuickAdd: 写进 ${file.path} 的内容又被覆盖了，已放弃重试 —— ` +
					"请检查是不是有别的东西在写这篇日志",
				10000,
			);
			return;
		}

		rewrites += 1;
		console.warn(`Appended entry vanished from ${file.path}, writing it again`);
		await params.app.vault.process(file, (value) => insertInto(value, options, makeBlock));
		new Notice(`日志被模板重写了一次，刚才那条已补回 ${file.path}`);
	}
}

async function resolveDailyLog(params, logPath, options) {
	const { TFile } = params.obsidian;
	const existing = params.app.vault.getAbstractFileByPath(logPath);

	if (existing instanceof TFile) return existing;
	if (existing || !options.createIfMissing) return null;

	return await createDailyLog(params, logPath, options);
}

/**
 * Create the day's log.
 *
 * This only creates an empty file and leaves the rest to Templater's folder
 * templates: `00 Daily Log` has a folder template and trigger_on_file_creation_mode
 * is "folder", so any file created in that folder is rendered once.
 *
 * Never call create_new_note_from_template here as well: that renders twice, and the
 * slower render writes the whole file back over what was appended. This bug has
 * happened: a quick note was written, then lost with its location seconds later.
 */
async function createDailyLog(params, logPath, options) {
	const { TFile } = params.obsidian;

	await ensureParentFolders(params.app, logPath);
	await params.app.vault.create(logPath, "");

	const file = params.app.vault.getAbstractFileByPath(logPath);
	if (!(file instanceof TFile)) return null;

	const settled = await waitForStableContent(params.app, file, options.heading);

	if (!settled) {
		new params.obsidian.Notice(
			"日志模板还没渲染完就超时了，接下来写入的内容有可能被它覆盖 —— " +
				"如果发现内容丢了，再记一次即可",
			8000,
		);
	}

	// The folder template did not run (its settings may have changed); add the heading so the content has a place.
	if (!(await params.app.vault.cachedRead(file)).trim()) {
		await params.app.vault.modify(file, `# ${options.heading}\n\n`);
	}

	return file;
}

/**
 * Wait for the template to render: the target heading is there, and two reads in a row match.
 * Returns true once settled, false on timeout. A timeout matters; the caller must tell the user.
 *
 * The heading alone is not enough: the template writes the whole file at once, but there
 * may be several writes around it (properties and body apart, or another plugin's). Append only once it settles.
 */
async function waitForStableContent(app, file, heading) {
	const rendered = new RegExp(`^#{1,6}\\s+${escapeRegExp(heading)}\\s*$`, "m");
	const deadline = Date.now() + TEMPLATE_RENDER_TIMEOUT_MS;
	let previous = null;

	while (Date.now() < deadline) {
		const content = await app.vault.cachedRead(file);

		if (content === previous && rendered.test(content)) return true;

		previous = content;
		await new Promise((resolve) => setTimeout(resolve, TEMPLATE_RENDER_POLL_MS));
	}

	console.warn(`Timed out waiting for the daily log template to render ${file.path}`);
	return false;
}

function insertInto(content, options, makeBlock) {
	return options.insert ? options.insert(content) : appendToSection(content, options.heading, makeBlock);
}

function appendToSection(content, heading, makeLine) {
	const lines = content.split("\n");
	const headingLine = new RegExp(`^(#{1,6})\\s+${escapeRegExp(heading)}\\s*$`);
	const start = lines.findIndex((line) => headingLine.test(line));

	if (start === -1) {
		return `${content.replace(/\s*$/, "")}\n\n# ${heading}\n\n${makeLine(1)}\n`;
	}

	const level = lines[start].match(/^#+/)[0].length;
	let end = lines.length;
	for (let i = start + 1; i < lines.length; i += 1) {
		const next = lines[i].match(/^(#{1,6})\s+/);
		if (next && next[1].length <= level) {
			end = i;
			break;
		}
	}

	const body = lines.slice(start + 1, end);
	const filled = body.filter((line) => line.trim());
	const placeholderOnly =
		filled.length > 0 && filled.every((line) => PLACEHOLDER.test(line));
	const kept = placeholderOnly ? [] : trimBlankEdges(body);
	const count = kept.filter((line) => LIST_ITEM.test(line)).length;

	return [
		...lines.slice(0, start + 1),
		"",
		...kept,
		makeLine(count + 1),
		"",
		...lines.slice(end),
	].join("\n");
}

function trimBlankEdges(lines) {
	let first = 0;
	let last = lines.length;
	while (first < last && !lines[first].trim()) first += 1;
	while (last > first && !lines[last - 1].trim()) last -= 1;
	return lines.slice(first, last);
}

const escapeRegExp = (value) => value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

async function ensureParentFolders(app, filePath) {
	const parts = filePath.split("/").filter(Boolean);
	parts.pop();
	let folder = "";
	for (const part of parts) {
		folder = folder ? `${folder}/${part}` : part;
		if (!app.vault.getAbstractFileByPath(folder)) {
			await app.vault.createFolder(folder);
		}
	}
}
