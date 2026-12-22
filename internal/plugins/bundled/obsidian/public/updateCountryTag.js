// A tag made by formatCountryTag starts with a flag of two regional indicators.
const COUNTRY_TAG = /^[\u{1F1E6}-\u{1F1FF}]{2}/u;

const toArray = (tags) => {
    if (Array.isArray(tags)) return tags.map((tag) => String(tag));
    if (typeof tags === "string") return tags.split(/[,\s]+/).filter(Boolean);
    return [];
};

/**
 * Update the country tag already in the tag list, in place, never adding one.
 * A note without a country tag is not given one; null means nothing needs to change.
 */
module.exports = function updateCountryTag(tags, countryTag) {
    if (!countryTag) return null;

    const current = toArray(tags);
    if (!current.some((tag) => COUNTRY_TAG.test(tag))) return null;

    let replaced = false;
    const updated = current
        .filter((tag) => {
            if (!COUNTRY_TAG.test(tag)) return true;
            if (replaced) return false;

            replaced = true;
            return true;
        })
        .map((tag) => COUNTRY_TAG.test(tag) ? countryTag : tag);

    // Do not write back when the tag is the same either, to avoid needless changes.
    const unchanged = Array.isArray(tags)
        && updated.length === current.length
        && updated.every((tag, index) => tag === current[index]);

    return unchanged ? null : updated;
};
