/**
 * Parse coordinates typed by hand, and tell "longitude, latitude" from "latitude, longitude".
 *
 * Any separator will do: a comma, a Chinese comma or a space.
 *
 * Latitude ends at ±90 and longitude at ±180: a number beyond 90 must be the longitude, which settles
 * the order. With both within ±90 either reading holds (maps mostly copy "latitude, longitude", and
 * notes store that too), and a wrong guess records another place, so show a picker whose
 * options spell out the latitude and longitude of each reading.
 *
 * Returns null when it cannot be parsed and undefined when the picker is cancelled: cancelling is
 * the user's own choice and should not bring up another "wrong format" notice.
 */
const inRange = (longitude, latitude) =>
    Math.abs(longitude) <= 180 && Math.abs(latitude) <= 90;

module.exports = async function parseCoordinates(tp, input) {
    const parts = String(input ?? "")
        .split(/[,，\s]+/)
        .filter(Boolean);

    if (parts.length !== 2) return null;

    const [first, second] = parts.map(Number);
    if (!Number.isFinite(first) || !Number.isFinite(second)) return null;

    const lonLat = inRange(first, second) ? { latitude: second, longitude: first } : null;
    const latLon = inRange(second, first) ? { latitude: first, longitude: second } : null;

    if (!lonLat) return latLon;
    if (!latLon) return lonLat;

    const picked = await tp.system.suggester(
        [
            `纬度 ${first}, 经度 ${second}`,
            `经度 ${first}, 纬度 ${second}`
        ],
        [latLon, lonLat],
        false,
        "这两个数哪个是纬度"
    );

    return picked ?? undefined;
};
