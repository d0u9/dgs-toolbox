<%*
/**
 * Update the weather in this note's frontmatter: only the `weather` and `temperature`
 * properties, never the location (that is `51 Update Location`'s job).
 *
 * An empty date means now. The past asks the archive first, today and later the forecast first, then the other.
 * When neither has numbers, say that the service did not answer or has no data yet.
 *
 * The date may carry a time: the temperature of the moment asks about that hour, looked up by the hour.
 *
 * A picker decides which temperature is recorded: the whole day's low and high, or the one number of the
 * moment. Logs and other notes have different defaults, listed first, but either can pick the other.
 *
 * Writes only frontmatter, never the body.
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

const parseDateValue = (value) => {
    if (value instanceof Date) {
        const date = moment(value);
        return date.isValid() ? { date, hasTime: true } : null;
    }

    const text = String(value ?? "").trim();
    if (!text) return null;

    const parsedInput = tp.user.parseDateInput(moment, text);
    if (parsedInput) return parsedInput;

    const withTime = moment.parseZone(
        text,
        [moment.ISO_8601, "YYYY-MM-DD HH:mm Z"],
        true
    );
    if (withTime.isValid()) return { date: withTime, hasTime: true };

    const dayOnly = moment.parseZone(text, "YYYY-MM-DD Z", true);
    return dayOnly.isValid() ? { date: dayOnly, hasTime: false } : null;
};

const initialDate = parseDateValue(frontmatter.date)
    ?? parseDateValue(frontmatter.createdAt)
    ?? { date: moment(), hasTime: true };
// Where the value has a time (createdAt, an article's date), the default keeps it: the temperature
// of the moment asks about an hour, which a calendar day alone cannot answer.
const defaultDate = initialDate.date.format(
    initialDate.hasTime ? "YYYY-MM-DD HH:mm Z" : "YYYY-MM-DD Z"
);

const dateInput = await tp.system.prompt(
    "Date / time / timezone (clear to use now)",
    defaultDate
);
if (dateInput === null) return;

const selectedDate = dateInput.trim()
    ? parseDateValue(dateInput)
    : { date: moment(), hasTime: true };

if (!selectedDate) {
    new tp.obsidian.Notice("Invalid date or time.");
    return;
}

const date = selectedDate.date;
const hasTime = selectedDate.hasTime;

// Where to look up the weather: the note's own coordinates, or ask when it has none. The coordinates
// property is written by us, always "latitude, longitude", so there is no order to guess.
const noteCoordinates = String(frontmatter.coordinates ?? "")
    .split(/[,，\s]+/)
    .filter(Boolean)
    .map(Number);

let location = null;

if (noteCoordinates.length === 2 && noteCoordinates.every(Number.isFinite)) {
    const [latitude, longitude] = noteCoordinates;
    // Weather goes by coordinates, but the backup source for China needs a city name, so look the place name up too.
    const place = await tp.user.reverseGeocode(tp, requestJson, latitude, longitude);
    location = {
        ...(place ?? {}),
        ...tp.user.formatCoordinates(latitude, longitude)
    };
} else {
    const source = await tp.system.suggester(
        ["当前位置", "输入城市"],
        ["here", "search"],
        false,
        "用哪里的天气"
    );

    if (!source) return;

    if (source === "here") {
        location = await tp.user.getLocation(tp, requestJson);
    } else {
        const query = await tp.system.prompt("城市（或邮编）", String(frontmatter.city ?? "").trim());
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
    }
}

if (!location?.city && !location?.coordinates) {
    new tp.obsidian.Notice("No matching location found.");
    return;
}

// The archive does not have today, so today must use live weather. "Today" is in this date's own time
// zone: a note's date carries the offset it had then, and at midnight in Sydney it is still the same evening in
// Beijing, so comparing with the device's today would take their today for the past.
// A log is about a whole day, so it records the day's high and low by default; other notes record the one
// number of the moment. The default is listed first, but either can pick the other: keeping the temperature of a
// moment in a late log, or how warm the day was in a travel note, is for the person to decide.
const isDailyLog = file.path.startsWith("00 Daily Log/");

const wholeDayOption = "一整天的最低和最高";
const momentOption = "此刻的气温";
const scopeChoices = isDailyLog
    ? [wholeDayOption, momentOption]
    : [momentOption, wholeDayOption];

const scope = await tp.system.suggester(
    scopeChoices,
    scopeChoices,
    false,
    "气温记哪个"
);
if (!scope) return;

const isWholeDay = scope === wholeDayOption;

// "The moment" asks for an hour, not a day. When it is now (the default left as is, or the input
// left empty), use live weather; any other time is looked up at its nearest hour. Within half an hour
// counts as now, since hourly data has only one value an hour anyway.
const isNow = Math.abs(date.diff(moment())) < 30 * 60 * 1000;
const needsHour = !isWholeDay && !isNow;

if (needsHour && !hasTime) {
    new tp.obsidian.Notice("那天的此刻是几点？日期里补上时刻，或者改选一整天。");
    return;
}

let weather = "";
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
    new tp.obsidian.Notice(
        isNow
            ? "Weather unavailable."
            : "No weather for that time: the weather service did not answer, or has no data for it yet."
    );
    return;
}

// Write only the two weather properties. The location is the note's own fact, and the one asked for here only
// says where to look up the weather: it is dropped afterwards, never written to country/region/city/locality/coordinates,
// and the country tag is left alone. To change the location, use 51 Update Location.
await app.fileManager.processFrontMatter(file, (properties) => {
    properties.weather = weather.condition;

    // A whole day records "low, high", the moment records one number. When nothing is found, keep the old value.
    if (isWholeDay) {
        if (dayTemperature) properties.temperature = dayTemperature.range;
    } else {
        properties.temperature = weather.temperature;
    }

    tp.user.orderFrontmatter(properties);
});

new tp.obsidian.Notice(
    isWholeDay && !dayTemperature
        ? `Weather updated, but the daily high/low is unavailable: ${location.city}, ${date.format("YYYY-MM-DD")}`
        : `Weather updated: ${location.city}, ${date.format("YYYY-MM-DD")}`
);
-%>
