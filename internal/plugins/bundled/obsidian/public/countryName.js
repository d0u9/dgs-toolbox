/**
 * How a country's name is shown: China in Chinese, every other country in English.
 * Falls back to the caller's name when countryCode is not recognised.
 */
module.exports = function countryName(countryCode, fallback = "") {
    const code = String(countryCode ?? "").toUpperCase();

    if (!/^[A-Z]{2}$/.test(code)) return fallback;
    if (code === "CN") return "中国";

    try {
        return new Intl.DisplayNames(["en"], { type: "region" }).of(code) ?? fallback;
    } catch {
        return fallback || code;
    }
};
