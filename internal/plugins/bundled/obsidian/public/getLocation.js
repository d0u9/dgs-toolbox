const emptyLocation = {
    city: "",
    locality: "",
    region: "",
    country: "",
    countryCode: "",
    latitude: "",
    longitude: "",
    coordinates: ""
};

const chinaSource = {
    name: "PConline (China backup)",
    url: "https://whois.pconline.com.cn/ipJson.jsp?json=true",
    normalize(data) {
        return {
            city: data.city ?? "",
            // PConline's region field is the district or county, which is the fourth level.
            locality: data.region ?? "",
            region: data.pro ?? "",
            country: "中国",
            countryCode: "CN",
            latitude: "",
            longitude: ""
        };
    }
};

const locationSources = [
    {
        name: "IPInfo",
        url: "https://ipinfo.io/json",
        normalize(data) {
            const [latitude = "", longitude = ""] = data.loc?.split(",") ?? [];

            return {
                city: data.city ?? "",
                locality: "",
                region: data.region ?? "",
                country: data.country ?? "",
                countryCode: data.country ?? "",
                latitude,
                longitude
            };
        }
    },
    {
        name: "IPAPI",
        url: "https://ipapi.co/json/",
        normalize(data) {
            return {
                city: data.city ?? "",
                locality: "",
                region: data.region ?? "",
                country: data.country_name ?? data.country_code ?? "",
                countryCode: data.country_code ?? "",
                latitude: data.latitude ?? "",
                longitude: data.longitude ?? ""
            };
        }
    },
    chinaSource
];

// Naming and coordinate format are applied here once, for both device location and IP.
const finalize = (tp, result) => ({
    ...result,
    country: tp.user.countryName(result.countryCode, result.country),
    ...tp.user.formatCoordinates(result.latitude, result.longitude)
});

const hasPlaceName = (value) => Boolean(value?.city || value?.region || value?.country);

/**
 * Try the device's own location first (mobile GPS, macOS CoreLocationCLI). Returns null when this platform
 * has none, or it is refused or times out; with coordinates but no place name, the names are empty.
 */
const deviceLocation = async (tp, requestJson) => {
    try {
        return await tp.user.getDeviceLocation(tp, requestJson);
    } catch (error) {
        console.warn("Device location lookup failed:", error);
        return null;
    }
};

const ipLocation = async (tp, requestJson) => {
    for (const source of locationSources) {
        try {
            const data = await requestJson(tp, source.url);
            let result = source.normalize(data);

            if (!hasPlaceName(result)) {
                throw new Error("Location data is empty");
            }

            if (result.countryCode === "CN" && source !== chinaSource) {
                try {
                    const localData = await requestJson(tp, chinaSource.url);
                    result = {
                        ...result,
                        ...chinaSource.normalize(localData),
                        latitude: result.latitude,
                        longitude: result.longitude
                    };
                } catch (error) {
                    console.warn("Chinese location localization failed:", error);
                }
            }

            return result;
        } catch (error) {
            console.warn(`${source.name} location lookup failed:`, error);
        }
    }

    return null;
};

module.exports = async function getLocation(tp, requestJson) {
    const device = await deviceLocation(tp, requestJson);

    if (hasPlaceName(device)) return finalize(tp, device);

    const ip = await ipLocation(tp, requestJson);

    // The device gave coordinates and only the place name is missing. Its coordinates are good to metres and
    // IP's are kilometres off, so keep the device's and take only the names from IP.
    if (device && ip) {
        return finalize(tp, {
            ...ip,
            latitude: device.latitude,
            longitude: device.longitude
        });
    }

    if (ip) return finalize(tp, ip);

    // Coordinates alone still beat nothing.
    if (device) return finalize(tp, device);

    return { ...emptyLocation };
};
