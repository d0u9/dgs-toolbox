/**
 * Search by place name and return locations of one common shape.
 *
 * The search uses Nominatim (OpenStreetMap). It knows districts, pinyin and English
 * names: "拱墅区", "gongshu" and "hangzhou" all find the same area. With no language set it
 * returns local names, which fits "China in Chinese, other countries in English".
 *
 * OSM's administrative levels for China are inconsistent, though (the parent of "拱墅区" is
 * the province, and the city is lost), so the search only finds coordinates. The four address
 * levels always come from reverseGeocode.js, which names them for device location too.
 *
 * options:
 *   context  {region, country}: known context, added to the query to tell places apart
 *   autoPick true takes the first result without showing a picker
 *   limit    number of candidates
 *   prompt   title of the picker
 */

const SEARCH_URL = "https://nominatim.openstreetmap.org/search";
const TIMEOUT_MS = 8000;

// Nominatim's usage policy requires callers to identify themselves in User-Agent.
const REQUEST_OPTIONS = {
    headers: { "User-Agent": "obsidian-daily-log-location/1.0" }
};

const search = async (tp, requestJson, query, limit) => {
    const url = [
        SEARCH_URL,
        `?q=${encodeURIComponent(query)}`,
        "&format=jsonv2",
        `&limit=${limit}`
    ].join("");

    try {
        const data = await requestJson(tp, url, TIMEOUT_MS, REQUEST_OPTIONS);
        return Array.isArray(data) ? data : [];
    } catch (error) {
        console.warn("Place search failed:", error);
        return [];
    }
};

module.exports = async function findPlace(tp, requestJson, query, options = {}) {
    const {
        context = null,
        autoPick = false,
        limit = 20,
        prompt = "Choose location"
    } = options;

    const trimmedQuery = String(query ?? "").trim();
    if (!trimmedQuery) return null;

    // Many places share a name ("朝阳区" is in Beijing and Changchun, "Epping" in four countries).
    // Adding known context to the query is what makes taking the first result reliable.
    const contextTerms = context
        ? [context.region, context.country].filter(Boolean).join(" ")
        : "";
    const searchQuery = contextTerms
        ? `${trimmedQuery} ${contextTerms}`
        : trimmedQuery;

    const results = await search(tp, requestJson, searchQuery, limit);
    if (!results.length) return null;

    // display_name holds the full hierarchy, so "朝阳区, 北京市, 中国" and
    // "朝阳区, 长春市, 吉林省, 中国" are told apart at a glance.
    const candidate = autoPick
        ? results[0]
        : await tp.system.suggester(
            results.map((result) => result.display_name),
            results,
            false,
            prompt
        );

    if (!candidate) return null;

    const place = await tp.user.reverseGeocode(
        tp,
        requestJson,
        candidate.lat,
        candidate.lon
    );

    if (!place) return null;

    return {
        ...place,
        country: tp.user.countryName(place.countryCode, place.country),
        ...tp.user.formatCoordinates(candidate.lat, candidate.lon)
    };
};
