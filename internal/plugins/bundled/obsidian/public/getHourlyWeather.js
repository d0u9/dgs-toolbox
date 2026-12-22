/**
 * The weather at one **moment**, as `{ condition, temperature }`, the same shape as
 * `getWeather`.
 *
 * `getWeather` only knows now and `getHistoricalWeather` gives a whole day, so only this
 * answers "cloudy, 18 degrees at three yesterday": it reads by the hour and takes the hour nearest the target.
 *
 * The date must carry its offset (a moment from parseZone). The hours are in the weather
 * source's local time, and different time zones would be hours apart, so never compare the
 * strings: convert to UTC instants and find the nearest. `utc_offset_seconds` is requested for this.
 *
 * The past asks the archive first, today and later the forecast first; when that has no answer or
 * no numbers, try the other, the same rule as `getDailyTemperature`. Returns null when neither has one.
 */

// The same mapping as getHistoricalWeather: conditions on the archive path are always English.
const weatherDescription = (code) => {
    if (code === 0) return "Clear";
    if ([1, 2, 3].includes(code)) return "Cloudy";
    if ([45, 48].includes(code)) return "Fog";
    if ([51, 53, 55, 56, 57].includes(code)) return "Drizzle";
    if ([61, 63, 65, 66, 67].includes(code)) return "Rain";
    if ([71, 73, 75, 77, 85, 86].includes(code)) return "Snow";
    if ([80, 81, 82].includes(code)) return "Showers";
    if ([95, 96, 99].includes(code)) return "Thunderstorm";
    return "";
};

module.exports = async function getHourlyWeather(tp, requestJson, location, date) {
    if (!location?.latitude || !location?.longitude) return null;
    if (!moment.isMoment(date)) return null;

    const nowThere = moment().utcOffset(date.utcOffset());
    const isPast = date.isBefore(nowThere, "day");
    const endpoints = isPast
        ? ["https://archive-api.open-meteo.com/v1/archive", "https://api.open-meteo.com/v1/forecast"]
        : ["https://api.open-meteo.com/v1/forecast", "https://archive-api.open-meteo.com/v1/archive"];

    // That moment may fall on the day before or after where the weather source is, so ask for a day more on each side.
    const urlFor = (endpoint) => [
        endpoint,
        `?latitude=${location.latitude}`,
        `&longitude=${location.longitude}`,
        `&start_date=${date.clone().subtract(1, "day").format("YYYY-MM-DD")}`,
        `&end_date=${date.clone().add(1, "day").format("YYYY-MM-DD")}`,
        "&hourly=temperature_2m,weather_code",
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
            const times = data?.hourly?.time;
            if (!Array.isArray(times) || !times.length) return null;

            const offsetMinutes = Number(data.utc_offset_seconds ?? 0) / 60;
            const target = date.valueOf();

            let index = -1;
            let closest = Infinity;

            times.forEach((time, i) => {
                const instant = moment.utc(time, "YYYY-MM-DDTHH:mm").subtract(offsetMinutes, "minutes");
                const distance = Math.abs(instant.valueOf() - target);
                if (distance < closest) {
                    closest = distance;
                    index = i;
                }
            });

            // More than an hour away means the moment is outside the range returned (forecasts reach some two weeks);
            // saying there is none beats giving another day's number.
            if (index === -1 || closest > 90 * 60 * 1000) return null;

            const temperature = Number(data.hourly.temperature_2m?.[index]);
            const code = Number(data.hourly.weather_code?.[index]);

            if (!Number.isFinite(temperature) || !Number.isFinite(code)) return null;

            return {
                condition: weatherDescription(code),
                temperature: Number(temperature.toFixed(1))
            };
        } catch (error) {
            console.warn("Hourly weather lookup failed:", url, error);
            return null;
        }
    }
};
