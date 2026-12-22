/**
 * Look up the four address levels from coordinates.
 *
 * Device location and place search both get country / region / city / locality here,
 * so the four levels are named one way.
 *
 * Chinese places are named in Chinese, all others in English. localityLanguage=zh mixes in
 * traditional characters (Shenzhen returns "龍崗區"), so Chinese uses zh-Hans.
 */

const REVERSE_URL = "https://api.bigdatacloud.net/data/reverse-geocode-client";
const NOMINATIM_URL = "https://nominatim.openstreetmap.org/reverse";
const TIMEOUT_MS = 8000;
const CHINESE_LOCALE = "zh-Hans";

// Nominatim's usage policy requires callers to identify themselves in User-Agent.
const NOMINATIM_OPTIONS = {
    headers: { "User-Agent": "obsidian-daily-log-location/1.0" }
};

const fetchPlace = async (tp, requestJson, latitude, longitude, language) => {
    const url = [
        REVERSE_URL,
        `?latitude=${latitude}`,
        `&longitude=${longitude}`,
        `&localityLanguage=${language}`
    ].join("");

    try {
        const data = await requestJson(tp, url, TIMEOUT_MS);

        const place = {
            city: data?.city ?? "",
            locality: data?.locality ?? "",
            region: data?.principalSubdivision ?? "",
            country: data?.countryName ?? "",
            countryCode: (data?.countryCode ?? "").toUpperCase()
        };

        // In small places two levels share a name; repeating it says nothing.
        if (place.locality === place.city) place.locality = "";

        // A result without a single place name is useless.
        if (!place.city && !place.region && !place.country) return null;

        return place;
    } catch (error) {
        console.warn(`Reverse geocoding failed (${language}):`, error);
        return null;
    }
};

/**
 * Nominatim as the backup lookup. Its field names differ from BigDataCloud's; this makes them one shape.
 *
 * Its administrative levels vary by country (a Chinese district's parent is sometimes the province), so it is
 * only a backup: when the main source is down, some name beats none, since without one everything
 * falls back to IP, which gives the city centre and not even a district.
 */
const fetchFromNominatim = async (tp, requestJson, latitude, longitude, language) => {
    const url = [
        NOMINATIM_URL,
        `?lat=${latitude}`,
        `&lon=${longitude}`,
        "&format=jsonv2",
        "&zoom=14",
        `&accept-language=${language}`
    ].join("");

    try {
        const data = await requestJson(tp, url, TIMEOUT_MS, NOMINATIM_OPTIONS);
        const address = data?.address;

        if (!address) return null;

        const place = {
            city: address.city ?? address.town ?? address.village ?? address.county ?? "",
            locality: address.suburb ?? address.city_district ?? address.district ?? "",
            region: address.state ?? address.province ?? "",
            country: address.country ?? "",
            countryCode: (address.country_code ?? "").toUpperCase()
        };

        if (place.locality === place.city) place.locality = "";
        if (!place.city && !place.region && !place.country) return null;

        return place;
    } catch (error) {
        console.warn(`Nominatim reverse geocoding failed (${language}):`, error);
        return null;
    }
};

module.exports = async function reverseGeocode(tp, requestJson, latitude, longitude) {
    const place = await fetchPlace(tp, requestJson, latitude, longitude, "en")
        ?? await fetchFromNominatim(tp, requestJson, latitude, longitude, "en");

    if (!place) return null;
    if (place.countryCode !== "CN") return place;

    const localized = await fetchPlace(
        tp,
        requestJson,
        latitude,
        longitude,
        CHINESE_LOCALE
    ) ?? await fetchFromNominatim(
        tp,
        requestJson,
        latitude,
        longitude,
        CHINESE_LOCALE
    );

    return localized ?? place;
};
