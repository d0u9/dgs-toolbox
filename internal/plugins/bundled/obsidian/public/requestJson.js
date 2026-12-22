/**
 * options are merged as they are into requestUrl's parameters, to carry custom request
 * headers (Nominatim requires callers to identify themselves in User-Agent).
 */
module.exports = async function requestJson(tp, url, timeoutMs = 3000, options = {}) {
    let timeoutId;

    const timeout = new Promise((_, reject) => {
        timeoutId = setTimeout(
            () => reject(new Error(`Request timed out after ${timeoutMs} ms`)),
            timeoutMs
        );
    });

    try {
        const response = await Promise.race([
            tp.obsidian.requestUrl({ url, ...options }),
            timeout
        ]);

        return response.json;
    } finally {
        clearTimeout(timeoutId);
    }
};
