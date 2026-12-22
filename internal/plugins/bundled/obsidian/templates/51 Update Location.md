<%*
/**
 * Update the four address levels and the coordinates in this note's frontmatter.
 *
 * The location has three sources:
 *   Current location  device location -> IP; overwrites the four levels and coordinates at once
 *   Place name        same name: only fills in coordinates; new name: pick a candidate and rewrite the levels
 *   Coordinates       latitude and longitude (order detected); the levels are looked up from them
 *
 * Writes only frontmatter, never the body. A country tag is updated only if the note has one, never added.
 */

// Templater replaces the selection with the template's output; updating properties must not touch the body, so output the selection as is.
tR = tp.file.selection();

const requestJson = tp.user.requestJson;
const file = app.workspace.getActiveFile();
if (!file) {
    new tp.obsidian.Notice("No active note found.");
    return;
}

const frontmatter = app.metadataCache.getFileCache(file)?.frontmatter ?? {};

const source = await tp.system.suggester(
    ["当前定位", "按地名搜索", "输入坐标"],
    ["device", "search", "coordinates"],
    false,
    "位置从哪来"
);

if (!source) return;

let location = null;
// Searching by city with the city unchanged is only for coordinates; leave the existing names alone.
let updateNames = true;

if (source === "device") {
    location = await tp.user.getLocation(tp, requestJson);

    if (!location.coordinates && !location.city && !location.region && !location.country) {
        new tp.obsidian.Notice("Location unavailable.");
        return;
    }
} else if (source === "coordinates") {
    const existingCoordinates = String(frontmatter.coordinates ?? "").trim();
    const input = await tp.system.prompt("坐标（纬经顺序自动判断）", existingCoordinates);

    if (input === null) return;

    const parsed = await tp.user.parseCoordinates(tp, input);
    if (parsed === null) {
        new tp.obsidian.Notice("Enter two numbers: a latitude and a longitude.");
    }
    if (!parsed) return;

    let place = null;
    try {
        place = await tp.user.reverseGeocode(
            tp,
            requestJson,
            parsed.latitude,
            parsed.longitude
        );
    } catch (error) {
        console.error("Reverse geocoding failed:", error);
    }

    // The user gave these coordinates, so write them even without a place name, and keep the existing names.
    updateNames = Boolean(place);

    location = {
        ...(place ?? {}),
        country: place ? tp.user.countryName(place.countryCode, place.country) : "",
        ...tp.user.formatCoordinates(parsed.latitude, parsed.longitude)
    };
} else {
    const existingCity = String(frontmatter.city ?? "").trim();
    const cityInput = await tp.system.prompt("地名，城市或区县", existingCity);

    if (cityInput === null) return;

    const city = cityInput.trim();
    if (!city) {
        new tp.obsidian.Notice("City cannot be empty.");
        return;
    }

    // With the city unchanged, rank by the existing region and country and take the first;
    // with a new city, let the user pick from the candidates.
    const cityChanged = city !== existingCity;
    updateNames = cityChanged;

    try {
        location = await tp.user.findPlace(tp, requestJson, city, {
            context: cityChanged
                ? null
                : { region: frontmatter.region, country: frontmatter.country },
            autoPick: !cityChanged
        });
    } catch (error) {
        console.error("Location lookup failed:", error);
        new tp.obsidian.Notice("Location lookup failed. Check your connection and try again.");
        return;
    }

    if (!location) {
        new tp.obsidian.Notice("No matching location found.");
        return;
    }
}

const countryTag = tp.user.formatCountryTag(
    location.countryCode,
    location.country
);

await app.fileManager.processFrontMatter(file, (properties) => {
    // When location fails and only names remain, do not erase the existing coordinates.
    if (location.coordinates) properties.coordinates = location.coordinates;

    if (updateNames) {
        properties.country = location.country;
        properties.region = location.region;
        properties.city = location.city;
        properties.locality = location.locality ?? "";

        // Update the country tag only when the note has one; otherwise add none.
        const tags = tp.user.updateCountryTag(properties.tags, countryTag);
        if (tags) properties.tags = tags;
    }

    tp.user.orderFrontmatter(properties);
});

const place = [
    location.locality,
    location.city,
    location.region,
    location.country
].filter(Boolean).join(", ");

new tp.obsidian.Notice(
    updateNames
        ? `Location updated: ${place || location.coordinates}`
        : `Coordinates updated: ${location.coordinates}`
);
-%>
