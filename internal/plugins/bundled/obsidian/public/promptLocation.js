const countries = [
    {
        label: "🇨🇳 中国",
        value: {
            country: "中国",
            countryCode: "CN"
        }
    },
    {
        label: "🇦🇺 Australia",
        value: {
            country: "Australia",
            countryCode: "AU"
        }
    }
];

// With no place name found, fall back to typing it all; there are no coordinates then, so weather goes by city name.
const manualLocation = async (tp) => {
    const selectedCountry = await tp.system.suggester(
        countries.map(({ label }) => label),
        countries.map(({ value }) => value),
        false,
        "Country"
    );
    const region = await tp.system.prompt("Region", "");
    const city = await tp.system.prompt("City", "");
    const locality = await tp.system.prompt("Locality（区/县，可留空）", "");

    return {
        city: city ?? "",
        locality: locality ?? "",
        region: region ?? "",
        country: selectedCountry?.country ?? "",
        countryCode: selectedCountry?.countryCode ?? "",
        latitude: "",
        longitude: "",
        coordinates: ""
    };
};

/**
 * Give a location by hand when automatic location fails.
 * Search by place name first: those results carry coordinates, which weather needs.
 */
module.exports = async function promptLocation(tp) {
    const cityInput = await tp.system.prompt("地名，城市或区县（留空则手动输入）", "");
    const city = (cityInput ?? "").trim();

    if (city) {
        try {
            const location = await tp.user.findPlace(tp, tp.user.requestJson, city);
            if (location) return location;
        } catch (error) {
            console.warn("Location lookup failed:", error);
        }

        new tp.obsidian.Notice("No matching location found. Enter it manually.");
    }

    return manualLocation(tp);
};
