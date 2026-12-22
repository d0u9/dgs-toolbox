/**
 * One request for every weather condition seen in a day and its high and low. Returns
 * `{ condition, conditions, min, max, range }` (Celsius, one decimal).
 * `range` is the one string written to frontmatter, `low, high`: like `coordinates`, one
 * property holding two numbers, which a formula in Bases splits to compare.
 *
 * A log is about a whole day, and the temperature at one moment does not say whether that day
 * was cold, so a log records these two. Other notes are about a moment and use `getWeather`'s single `temperature`.
 *
 * Today and later ask the forecast first, the past asks the archive first. When the first does
 * not answer or has no numbers, try the other: the forecast service has been down entirely, the
 * archive has the day's numbers too, and the forecast reaches back months. Give the date as a moment with its
 * offset, so "today" is today in that place. Returns null without coordinates or when neither has an answer.
 */
module.exports = async function getDailyTemperature(tp, requestJson, location, date) {
    if (!location?.latitude || !location?.longitude) return null;

    // Given a moment with its offset (a note's date carries its own), past or future is decided
    // in that time zone. Late night in Sydney is still the same evening in Beijing; comparing
    // with the device's today would take their today for the past and ask an archive that lacks it.
    // A bare date string has no time zone to go by, so the device's is used.
    const zoned = moment.isMoment(date) ? date : moment(date, "YYYY-MM-DD", true);
    const day = zoned.format("YYYY-MM-DD");
    const nowThere = moment().utcOffset(zoned.utcOffset());

    const isPast = zoned.isBefore(nowThere, "day");
    const endpoints = isPast
        ? ["https://archive-api.open-meteo.com/v1/archive", "https://api.open-meteo.com/v1/forecast"]
        : ["https://api.open-meteo.com/v1/forecast", "https://archive-api.open-meteo.com/v1/archive"];

    const descriptions = location.countryCode === "CN"
        ? {
            0: "晴", 1: "多云", 2: "多云", 3: "多云", 45: "雾", 48: "雾",
            51: "毛毛雨", 53: "毛毛雨", 55: "毛毛雨", 56: "毛毛雨", 57: "毛毛雨",
            61: "雨", 63: "雨", 65: "雨", 66: "雨", 67: "雨",
            71: "雪", 73: "雪", 75: "雪", 77: "雪", 80: "阵雨", 81: "阵雨",
            82: "阵雨", 85: "雪", 86: "雪", 95: "雷暴", 96: "雷暴", 99: "雷暴"
        }
        : {
            0: "Clear", 1: "Cloudy", 2: "Cloudy", 3: "Cloudy", 45: "Fog", 48: "Fog",
            51: "Drizzle", 53: "Drizzle", 55: "Drizzle", 56: "Drizzle", 57: "Drizzle",
            61: "Rain", 63: "Rain", 65: "Rain", 66: "Rain", 67: "Rain",
            71: "Snow", 73: "Snow", 75: "Snow", 77: "Snow", 80: "Showers", 81: "Showers",
            82: "Showers", 85: "Snow", 86: "Snow", 95: "Thunderstorm",
            96: "Thunderstorm", 99: "Thunderstorm"
        };

    const urlFor = (endpoint) => [
        endpoint,
        `?latitude=${location.latitude}`,
        `&longitude=${location.longitude}`,
        `&start_date=${day}`,
        `&end_date=${day}`,
        "&hourly=weather_code",
        "&daily=temperature_2m_max,temperature_2m_min",
        "&temperature_unit=celsius",
        "&timezone=auto"
    ].join("");

    for (const endpoint of endpoints) {
        const result = await lookup(urlFor(endpoint));
        if (result) return result;
    }
    return null;

    async function lookup(url) {
        try {
            const data = await requestJson(tp, url, 8000);
            const max = Number(data?.daily?.temperature_2m_max?.[0]);
            const min = Number(data?.daily?.temperature_2m_min?.[0]);
            const times = data?.hourly?.time;
            const codes = data?.hourly?.weather_code;

            if (
                !Number.isFinite(max)
                || !Number.isFinite(min)
                || !Array.isArray(times)
                || !Array.isArray(codes)
            ) return null;

            // For today, count only conditions seen so far; do not record the forecast for the rest of the day as fact.
            // The response's hours are local to the place; use its UTC offset to turn them into instants before comparing.
            const offsetMinutes = Number(data.utc_offset_seconds ?? 0) / 60;
            const isToday = zoned.isSame(nowThere, "day");
            const now = moment().valueOf();
            const conditions = [];

            times.forEach((time, index) => {
                const instant = moment.utc(time, "YYYY-MM-DDTHH:mm")
                    .subtract(offsetMinutes, "minutes")
                    .valueOf();
                if (isToday && instant > now) return;

                const condition = descriptions[Number(codes[index])];
                if (condition && !conditions.includes(condition)) conditions.push(condition);
            });

            if (!conditions.length) return null;

            return {
                condition: conditions.join(", "),
                conditions,
                min: Number(min.toFixed(1)),
                max: Number(max.toFixed(1)),
                range: `${min.toFixed(1)}, ${max.toFixed(1)}`
            };
        } catch (error) {
            console.warn("Daily temperature lookup failed:", url, error);
            return null;
        }
    }
};
