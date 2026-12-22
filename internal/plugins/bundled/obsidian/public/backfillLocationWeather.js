/**
 * Fill in location and weather afterwards.
 *
 * Both need the network, and waiting for them would make a new note take seconds. A
 * template writes the whole file back when rendered, erasing what was appended meanwhile.
 *
 * So creation writes only empty properties, at once, and this fills them in later. It uses
 * `processFrontMatter`, which **changes only properties, never the body**, so however late
 * it lands, it cannot overwrite anything in the body.
 *
 * **Only empty properties are filled**: one with a value is never touched. A log made by
 * dgs capture carries the capture's coordinates and place names; this adds only the weather,
 * temperature and flag tag it cannot. Coordinates already there are used for the lookup, not
 * this device's position now. The device is asked only when they are empty too, and only when
 * the caller allows it (locateDevice, allowed by default): for a past day's log, where the device is now means nothing, so leave them empty.
 *
 * Callers must not await this: let it run in the background so the note appears first.
 */

// The file reaches the disk only after the template renders; wait for it to appear.
const FILE_WAIT_TIMEOUT_MS = 15000;
const FILE_WAIT_POLL_MS = 200;

// A tag made by formatCountryTag starts with a flag of two regional indicators.
const COUNTRY_TAG = /^[\u{1F1E6}-\u{1F1FF}]{2}/u;

const waitForFile = async (app, path) => {
    const deadline = Date.now() + FILE_WAIT_TIMEOUT_MS;

    while (Date.now() < deadline) {
        const file = app.vault.getAbstractFileByPath(path);
        if (file && "extension" in file) return file;
        await new Promise((resolve) => setTimeout(resolve, FILE_WAIT_POLL_MS));
    }

    return null;
};

const blank = (value) => value === undefined || value === null || String(value).trim() === "";

const toTags = (tags) => {
    if (Array.isArray(tags)) return tags.map((tag) => String(tag));
    if (typeof tags === "string") return tags.split(/[,\s]+/).filter(Boolean);
    return [];
};

const hasCountryTag = (tags) => toTags(tags).some((tag) => COUNTRY_TAG.test(tag));

/**
 * The coordinates in the properties, read as "latitude, longitude". Unreadable means none:
 * unlike the manual templates this does not ask, since it runs in the background.
 */
const coordinatesOf = (value) => {
    const parts = String(value ?? "").split(/[,，\s]+/).filter(Boolean).map(Number);
    if (parts.length !== 2 || !parts.every(Number.isFinite)) return null;
    const [latitude, longitude] = parts;
    if (Math.abs(latitude) > 90 || Math.abs(longitude) > 180) return null;
    return { latitude, longitude };
};

/** The file's properties now. A new file may not be in metadataCache yet, so read it directly. */
const readFrontmatter = async (tp, file) => {
    const text = await app.vault.read(file);
    const match = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/.exec(text);
    if (!match) return {};
    try {
        return tp.obsidian.parseYaml(match[1]) ?? {};
    } catch {
        return {};
    }
};

/**
 * Where the note is: its own coordinates if any, reverse geocoded when the place names or country code are missing; otherwise ask the device.
 * The names returned are only what was found; the caller decides what to write by what is empty.
 */
const locate = async (tp, existing, wantCountryCode, locateDevice) => {
    const known = coordinatesOf(existing.coordinates);
    if (!known) return locateDevice ? tp.user.getLocation(tp, tp.user.requestJson) : null;

    const named = ["country", "region", "city", "locality"].some((key) => !blank(existing[key]));
    let place = null;
    if (!named || wantCountryCode) {
        try {
            place = await tp.user.reverseGeocode(tp, tp.user.requestJson, known.latitude, known.longitude);
        } catch (error) {
            console.warn("Backfill reverse geocoding failed:", error);
        }
    }
    return {
        ...(place ?? {}),
        ...(place ? { country: tp.user.countryName(place.countryCode, place.country) } : {}),
        latitude: known.latitude,
        longitude: known.longitude,
        coordinates: existing.coordinates
    };
};

module.exports = async function backfillLocationWeather(tp, path, options = {}) {
    const { Notice } = tp.obsidian;
    const file = await waitForFile(app, path);

    if (!file) {
        console.warn(`Backfill gave up: ${path} never appeared`);
        return;
    }

    // A log records the whole day's high and low; other notes record the one number of the moment.
    // date is a moment with its offset (a date string is accepted too); "that day" is by its own time zone.
    const { dailyTemperature = false, countryTag = false, date = moment(), locateDevice = true } = options;

    const existing = await readFrontmatter(tp, file);
    const wantsWeather = blank(existing.weather) || blank(existing.temperature);
    const wantsTag = countryTag && !hasCountryTag(existing.tags);
    const wantsPlace = ["coordinates", "country", "region", "city", "locality"].some((key) => blank(existing[key]));

    if (!wantsWeather && !wantsTag && !wantsPlace) return;
    // No coordinates, and the device may not be asked: nothing can be looked up, so leave it empty quietly.
    if (!locateDevice && !coordinatesOf(existing.coordinates)) return;

    let location = null;
    let weather = null;
    let dayTemperature = null;

    try {
        location = await locate(tp, existing, wantsTag, locateDevice);

        if (wantsWeather && location) {
            if (dailyTemperature) {
                // For a log, one request gets every condition seen in the day and the low and high.
                dayTemperature = await tp.user.getDailyTemperature(
                    tp,
                    tp.user.requestJson,
                    location,
                    date
                );
                weather = dayTemperature;
            } else if (location.city || (location.latitude && location.longitude)) {
                weather = await tp.user.getWeather(tp, location, tp.user.requestJson);
            }
        }
    } catch (error) {
        console.warn("Backfill lookup failed:", error);
    }

    const hasLocation = Boolean(
        location && (location.country || location.region || location.city || location.coordinates)
    );

    if (!hasLocation && !weather && !dayTemperature) {
        // An empty property is better than a wrong one; templates 51 and 52 can fill it by hand at any time.
        new Notice("位置和天气都没查到，属性先留空 —— 可以用 51 / 52 手动补", 8000);
        return;
    }

    await app.fileManager.processFrontMatter(file, (properties) => {
        const fill = (key, value) => {
            if (blank(properties[key]) && !blank(value)) properties[key] = value;
        };

        if (hasLocation) {
            fill("coordinates", location.coordinates);
            fill("country", location.country);
            fill("region", location.region);
            fill("city", location.city);
            fill("locality", location.locality);

            if (countryTag && !hasCountryTag(properties.tags)) {
                // Take the country name from the note (just filled in or already there), for when no country code is found.
                const tag = tp.user.formatCountryTag(location.countryCode, properties.country || location.country);
                // Without a country code the tag is a country name, not a flag: do not add it twice.
                const tags = toTags(properties.tags);
                if (tag && !tags.includes(tag)) properties.tags = [...tags, tag];
            }
        }

        if (weather) {
            fill("weather", weather.condition);
            if (!dailyTemperature) fill("temperature", weather.temperature);
        }

        // A log's temperature is one "low, high" string, not the number of the moment.
        if (dayTemperature) fill("temperature", dayTemperature.range);

        tp.user.orderFrontmatter(properties);
    });

    if (wantsWeather && (!weather || (dailyTemperature && !dayTemperature))) {
        new Notice("天气没查全，缺的属性先留空 —— 可以用 52 Update Weather 手动补", 6000);
    }
};
