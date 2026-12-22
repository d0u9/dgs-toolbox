/**
 * Wrap QuickAdd's params as Templater's `tp`, so the scripts in this folder need not know
 * who calls them: they depend only on `tp.obsidian`, `tp.user` and `tp.system`.
 *
 * This file lives in 00 Public because it serves how others use the implementation. QuickAdd's
 * side only reads and evals it; the rest of the loading is done here, once.
 *
 * The whole folder must be loaded up front: getLocation calls tp.user.countryName and
 * tp.user.formatCoordinates synchronously, and lazy loading would turn them into Promises.
 */
module.exports = async function quickAddShim(params, libFolder) {
	const user = await loadLib(params.app, libFolder);

	return {
		obsidian: params.obsidian,
		user,
		system: {
			// A cancelled prompt returns null in Templater and undefined in QuickAdd.
			// Make it null, so the scripts' `=== null` checks hold.
			prompt: async (header, defaultValue) => {
				const value = await params.quickAddApi.inputPrompt(
					header,
					"",
					defaultValue ?? "",
				);
				return value === undefined ? null : value;
			},
			suggester: async (displayItems, actualItems) => {
				const value = await params.quickAddApi.suggester(
					displayItems,
					actualItems,
				);
				return value === undefined ? null : value;
			},
		},
	};
};

async function loadLib(app, folder) {
	// .js is not a note format Obsidian knows; reading the file system through the adapter is simplest.
	// Subfolders too: libraries in vendor/ are registered by file name like top-level scripts,
	// matching what Templater's recursive scan gives.
	const user = {};

	const walk = async (path) => {
		const listing = await app.vault.adapter.list(path);

		for (const file of listing?.files ?? []) {
			if (!file.endsWith(".js")) continue;
			const name = file.split("/").pop().replace(/\.js$/, "");
			try {
				user[name] = evaluateScript(await app.vault.adapter.read(file), file);
			} catch (error) {
				console.warn(`Loading ${file} failed:`, error);
			}
		}

		for (const child of listing?.folders ?? []) await walk(child);
	};

	await walk(folder);

	return user;
};

function evaluateScript(code, path) {
	const module = { exports: {} };
	const load = new Function(
		"module",
		"exports",
		"require",
		`${code}\n//# sourceURL=${path}`,
	);

	// getDeviceLocation needs require("child_process") on desktop; mobile has no
	// require, and its own typeof check falls back to null.
	load(
		module,
		module.exports,
		typeof require === "function" ? require : undefined,
	);

	return module.exports;
}
