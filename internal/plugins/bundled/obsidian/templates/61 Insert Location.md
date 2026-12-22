<%*
/**
 * Insert location text at the cursor: first ask where the location comes from, then which part to insert.
 * For a map link, also pick the map service; a clickable Markdown link is inserted.
 *
 * The three sources are those of `51 Update Location`: in a note about somewhere else, the place
 * named in the body need not be where one stands now:
 *   Current location  device location (mobile GPS, macOS CoreLocationCLI) -> IP lookup
 *   Place name        many places share a name; pick from the candidates
 *   Coordinates       latitude and longitude (order detected); the four levels are looked up from them
 *
 * Inserts text only; changes no frontmatter and adds no tag.
 */

tR = "";

const requestJson = tp.user.requestJson;
const file = app.workspace.getActiveFile();
const frontmatter = file
    ? app.metadataCache.getFileCache(file)?.frontmatter ?? {}
    : {};

const source = await tp.system.suggester(
    ["当前定位", "按地名搜索", "输入坐标"],
    ["device", "search", "coordinates"],
    false,
    "位置从哪来"
);

if (!source) return;

// Nothing was found only when all four levels and the coordinates are missing.
const isEmpty = (value) => !value?.coordinates
    && !value?.locality
    && !value?.city
    && !value?.region
    && !value?.country;

let location = null;

if (source === "device") {
    location = await tp.user.getLocation(tp, requestJson);

    // When every way of locating fails, one can still be given by hand, as before.
    if (isEmpty(location)) location = await tp.user.promptLocation(tp);
} else if (source === "coordinates") {
    const input = await tp.system.prompt(
        "坐标（纬经顺序自动判断）",
        String(frontmatter.coordinates ?? "").trim()
    );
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

    // These coordinates were given by hand, so they can be inserted even without a place name.
    location = {
        ...(place ?? {}),
        country: place ? tp.user.countryName(place.countryCode, place.country) : "",
        ...tp.user.formatCoordinates(parsed.latitude, parsed.longitude)
    };
} else {
    const query = await tp.system.prompt(
        "地名，城市或区县",
        String(frontmatter.city ?? "").trim()
    );
    if (!query?.trim()) return;

    try {
        // Many places share a name; findPlace shows the candidates to pick from.
        location = await tp.user.findPlace(tp, requestJson, query.trim(), {
            prompt: "选一个地方"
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

if (isEmpty(location)) {
    new tp.obsidian.Notice("Location unavailable.");
    return;
}

const address = [
    location.locality,
    location.city,
    location.region,
    location.country
].filter(Boolean);

// Levels not found this time are left out of the picker, which saves scrolling on a phone.
const options = [
    {
        label: "地图链接（高德 · Google · Apple）",
        kind: "map-group",
        preview: address.join(", ") || location.coordinates
    },
    { label: "坐标", value: location.coordinates },
    { label: "完整地址", value: address.join(", ") },
    { label: "区/县", value: location.locality },
    { label: "城市", value: location.city },
    { label: "省/州", value: location.region },
    { label: "国家", value: location.country },
    {
        label: "完整地址 + 坐标",
        value: [address.join(", "), location.coordinates].filter(Boolean).join(" · ")
    },
    {
        label: "地图链接（选一家）",
        kind: "map",
        preview: address.join(", ") || location.coordinates
    }
].filter((option) => option.kind === "map" || option.kind === "map-group"
    ? location.latitude && location.longitude
    : option.value);

if (!options.length) {
    new tp.obsidian.Notice("No location found.");
    return;
}

// The picker shows each item's actual content, so what will be inserted is known beforehand.
const chosen = await tp.system.suggester(
    options.map((option) => `${option.label}  —  ${option.preview ?? option.value}`),
    options,
    false,
    "插入什么"
);

if (!chosen) return;

if (chosen.kind === "map" || chosen.kind === "map-group") {
    const label = location.locality || location.city || location.region || location.country;
    const links = tp.user.mapLinks(
        location.latitude,
        location.longitude,
        label,
        chosen.kind === "map-group" ? ["高德", "Google", "Apple"] : null
    );
    if (chosen.kind === "map-group") {
        tR = links.map((link) => `[${link.short}](${link.url})`).join(" · ");
    } else {
        const picked = await tp.system.suggester(
            links.map((link) => link.name),
            links,
            false,
            "用哪家地图"
        );
        if (!picked) return;

        tR = `[${picked.short}](${picked.url})`;
    }
} else {
    tR = chosen.value;
}
-%>
