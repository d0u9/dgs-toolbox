/**
 * Make links to each map service for one set of coordinates.
 *
 * Coordinates are always handed over as WGS-84, which device location and geocoding give. The two
 * Chinese services use shifted coordinate systems, so state the source system and let them convert:
 *   Amap    coordinate=wgs84
 *   Baidu   coord_type=wgs84
 * Without it a point in China is off by hundreds of metres; elsewhere it makes no difference.
 *
 * `label` only names the pin; the coordinates decide the position.
 */

const PROVIDERS = [
    {
        name: "Apple 地图",
        short: "Apple",
        url: (lat, lng, label) =>
            `https://maps.apple.com/?ll=${lat},${lng}${label ? `&q=${label}` : ""}`
    },
    {
        name: "高德地图",
        short: "高德",
        url: (lat, lng, label) =>
            `https://uri.amap.com/marker?position=${lng},${lat}&coordinate=wgs84${label ? `&name=${label}` : ""}`
    },
    {
        name: "Google 地图",
        short: "Google",
        url: (lat, lng) =>
            `https://www.google.com/maps/search/?api=1&query=${lat},${lng}`
    },
    {
        name: "百度地图",
        short: "百度",
        url: (lat, lng, label) =>
            `https://api.map.baidu.com/marker?location=${lat},${lng}&coord_type=wgs84&output=html${label ? `&title=${label}` : ""}`
    },
    {
        name: "OpenStreetMap",
        short: "OSM",
        url: (lat, lng) =>
            `https://www.openstreetmap.org/?mlat=${lat}&mlon=${lng}#map=17/${lat}/${lng}`
    }
];

/**
 * wanted says which services, by name or short name, as a comma-separated string or an array.
 * Without it, all of them. Returns `[{ name, short, url }]` in the order of wanted.
 */
module.exports = function mapLinks(latitude, longitude, label = "", wanted = null) {
    const encoded = label ? encodeURIComponent(label) : "";

    const names = Array.isArray(wanted)
        ? wanted
        : String(wanted ?? "").split(",").map((value) => value.trim()).filter(Boolean);

    const picked = names.length
        ? names
            .map((value) => PROVIDERS.find((p) => p.name === value || p.short === value))
            .filter(Boolean)
        : PROVIDERS;

    return picked.map((provider) => ({
        name: provider.name,
        short: provider.short,
        url: provider.url(latitude, longitude, encoded)
    }));
};

module.exports.providers = PROVIDERS;
