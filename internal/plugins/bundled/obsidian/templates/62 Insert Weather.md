<%*
/**
 * Insert the weather at the cursor.
 *
 * Three questions: which day (a time is allowed), where, and the whole day or the moment.
 *
 * "The moment" asks about an hour: today without a time is live weather now; with a time, or on
 * another day, that hour is looked up.
 *
 * The time defaults to now: weather put into body text is mostly about this moment, and another day
 * only needs the input edited. The location has the three choices of `51` / `61`: current location, place
 * name, coordinates; the last is prefilled from the note's frontmatter when it has them.
 *
 * Inserts text only; changes no frontmatter and adds no tag. To change properties, use
 * `52 Update Weather`.
 */

tR = "";

const requestJson = tp.user.requestJson;
const file = app.workspace.getActiveFile();
const frontmatter = file
    ? app.metadataCache.getFileCache(file)?.frontmatter ?? {}
    : {};

// ---- Which day ----

// hasTime is carried all the way: the weather of the moment asks about an hour, which a calendar day cannot answer.
const parseDateValue = (value) => {
    if (value instanceof Date) {
        const date = moment(value);
        return date.isValid() ? { date, hasTime: true } : null;
    }

    const text = String(value ?? "").trim();
    if (!text) return null;

    const parsed = tp.user.parseDateInput(moment, text);
    if (parsed) return parsed;

    const withTime = moment.parseZone(
        text,
        [moment.ISO_8601, "YYYY-MM-DD HH:mm Z"],
        true
    );
    if (withTime.isValid()) return { date: withTime, hasTime: true };

    const dayOnly = moment.parseZone(text, "YYYY-MM-DD Z", true);
    return dayOnly.isValid() ? { date: dayOnly, hasTime: false } : null;
};

// Defaults to now, with time and offset: which day and hour to look up go by that place's time zone,
// and an offset must be visible to be changed. For another day, edit this input.
const dateInput = await tp.system.prompt(
    "日期 / 时刻 / 时区（留空则用现在）",
    moment().format("YYYY-MM-DD HH:mm Z")
);
if (dateInput === null) return;

const selected = dateInput.trim()
    ? parseDateValue(dateInput)
    : { date: moment(), hasTime: true };

if (!selected) {
    new tp.obsidian.Notice(`Unrecognized date: ${dateInput}`);
    return;
}

const date = selected.date;

// ---- Where ----

const source = await tp.system.suggester(
    ["当前定位", "按地名搜索", "输入坐标"],
    ["device", "search", "coordinates"],
    false,
    "位置从哪来"
);

if (!source) return;

let location = null;

if (source === "device") {
    location = await tp.user.getLocation(tp, requestJson);
} else if (source === "coordinates") {
    // Prefill the note's own coordinates: weather inserted in a note is mostly about the place it records.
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
        // Weather goes by coordinates, but the backup source for China needs a city name, so look the place name up too.
        place = await tp.user.reverseGeocode(
            tp,
            requestJson,
            parsed.latitude,
            parsed.longitude
        );
    } catch (error) {
        console.error("Reverse geocoding failed:", error);
    }

    location = {
        ...(place ?? {}),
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
        new tp.obsidian.Notice("Location lookup failed.");
        return;
    }
}

if (!location?.city && !location?.coordinates) {
    new tp.obsidian.Notice("Location unavailable.");
    return;
}

// ---- Whole day or the moment ----

const wholeDayOption = "一整天的最低和最高";
const momentOption = "此刻的气温";
// A past day has no "now", only a whole day. "Today" is in this date's own time zone:
// a note's date carries the offset it had then, and at midnight in Sydney it is still the same evening in
// Beijing, so comparing with the device's today would take their today for the past.
const isToday = date.isSame(moment().utcOffset(date.utcOffset()), "day");
const scopeChoices = isToday
    ? [momentOption, wholeDayOption]
    : [wholeDayOption, momentOption];

const scope = await tp.system.suggester(
    scopeChoices,
    scopeChoices,
    false,
    "气温记哪个"
);
if (!scope) return;

const isWholeDay = scope === wholeDayOption;

// ---- Look up ----

// "The moment" asks for an hour, not a day. When it is now (the default left as is, or the input
// left empty), use live weather; any other time is looked up at its nearest hour. Within half an hour
// counts as now, since hourly data has only one value an hour anyway.
const isNow = Math.abs(date.diff(moment())) < 30 * 60 * 1000;
const needsHour = !isWholeDay && !isNow;

if (needsHour && !selected.hasTime) {
    new tp.obsidian.Notice("那天的此刻是几点？日期里补上时刻，或者改选一整天。");
    return;
}

let weather = null;
let dayTemperature = null;

try {
    if (isWholeDay) {
        // One request gets hourly conditions and the day's low and high; a past day counts in full, today
        // counts only conditions seen up to now.
        dayTemperature = await tp.user.getDailyTemperature(
            tp,
            requestJson,
            location,
            date
        );
        weather = dayTemperature;
    } else if (needsHour) {
        weather = await tp.user.getHourlyWeather(tp, requestJson, location, date);
    } else {
        weather = await tp.user.getWeather(tp, location, requestJson);
    }
} catch (error) {
    console.error("Weather lookup failed:", error);
}

if (!weather) {
    // Historical data lags a few days; dates too recent are not found.
    new tp.obsidian.Notice(
        isNow
            ? "Weather unavailable."
            : "No weather for that time: the weather service did not answer, or has no data for it yet."
    );
    return;
}

if (isWholeDay && !dayTemperature) {
    new tp.obsidian.Notice("No daily high/low for that date.");
    return;
}

// Body text reads as a sentence, so condition and temperature are joined only here. Properties must not hold such a string.
const temperatureText = isWholeDay
    ? `${dayTemperature.min}~${dayTemperature.max}°C`
    : Number.isFinite(weather.temperature)
        ? `${weather.temperature}°C`
        : "";

tR = [weather.condition, temperatureText].filter(Boolean).join(", ");
-%>
