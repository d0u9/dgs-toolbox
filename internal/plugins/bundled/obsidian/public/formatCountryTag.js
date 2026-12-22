/**
 * Country tag: flag and ISO 3166-1 alpha-2 code, such as 🇨🇳-CN or 🇦🇺-AU.
 *
 * A tag is an index key, not an address for people: fixed width, ASCII and unambiguous
 * matter more than readable, so it uses the code, not the name. "China in Chinese, others in
 * English" therefore stays in countryName.js alone, for properties and body text, and is not repeated here.
 *
 * An unrecognised code falls back to the cleaned country name: a tag cannot hold spaces or
 * punctuation, so they all become separators. This fallback stays because no tag is worse than a poor one.
 */
module.exports = function formatCountryTag(countryCode, country) {
    const code = String(countryCode ?? "").toUpperCase();

    if (/^[A-Z]{2}$/.test(code)) {
        const flag = String.fromCodePoint(
            ...code.split("").map((letter) => letter.charCodeAt(0) + 127397)
        );
        return `${flag}-${code}`;
    }

    return String(country ?? "")
        .replace(/[^\p{L}\p{N}]+/gu, "-")
        .replace(/^-+|-+$/g, "");
};
