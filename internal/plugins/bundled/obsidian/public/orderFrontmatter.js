/**
 * Put frontmatter in the vault's one order. Properties that are absent are ignored; those not
 * in the list go last, in the order they had.
 */
module.exports = function orderFrontmatter(properties) {
    const orderedKeys = [
        "date",
        "dayOfTheYear",
        "createdAt",
        "updatedAt",
        "coordinates",
        "country",
        "region",
        "city",
        "locality",
        "temperature",
        "weather",
        "weatherNote",
        "tags",
        "arrivedAt",
        "departedAt"
    ];

    const keys = Object.keys(properties);
    const values = new Map(keys.map((key) => [key, properties[key]]));
    const orderedKeySet = new Set(orderedKeys);
    const reordered = [
        ...orderedKeys.filter((key) => values.has(key)),
        ...keys.filter((key) => !orderedKeySet.has(key))
    ];

    for (const key of keys) delete properties[key];
    for (const key of reordered) properties[key] = values.get(key);
};
