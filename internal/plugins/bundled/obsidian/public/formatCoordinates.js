const formatCoordinate = (value) => {
    // Number("") is 0, so an empty value has to be rejected before converting.
    if (value === null || value === undefined || String(value).trim() === "") {
        return "";
    }

    const coordinate = Number(value);
    return Number.isFinite(coordinate) ? coordinate.toFixed(8) : "";
};

/**
 * One coordinate format: 8 decimal places, the string in "latitude, longitude" order.
 */
module.exports = function formatCoordinates(latitude, longitude) {
    const formattedLatitude = formatCoordinate(latitude);
    const formattedLongitude = formatCoordinate(longitude);

    return {
        latitude: formattedLatitude,
        longitude: formattedLongitude,
        coordinates: formattedLatitude && formattedLongitude
            ? `${formattedLatitude}, ${formattedLongitude}`
            : ""
    };
};
