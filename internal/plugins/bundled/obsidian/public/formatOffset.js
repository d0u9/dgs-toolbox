/**
 * Write a time zone offset in hours: `+10`, `+8`, `-3`, a half hour as `+9.5`,
 * and a 45-minute one like Nepal's as `+5.75`.
 *
 * Shorter than ISO's `+10:00`, and the difference in hours shows at a glance. Time is
 * already cramped in an entry, so three characters saved are worth having.
 */
module.exports = function formatOffset(date) {
    const minutes = date.utcOffset();
    const hours = minutes / 60;
    const sign = minutes < 0 ? "-" : "+";

    // Whole hours have no decimals, half hours are .5, three quarters .75
    const value = Math.abs(hours)
        .toFixed(2)
        .replace(/0+$/, "")
        .replace(/\.$/, "");

    return `${sign}${value}`;
};
