/**
 * Device location. Each platform uses what really works there:
 *
 *   iOS / Android    navigator.geolocation
 *   macOS            CoreLocationCLI --json
 *   Windows / Linux  nothing available; returns null
 *
 * On desktop, Electron's navigator.geolocation uses Google's location service without an API key
 * and always fails, so desktop never tries it.
 *
 * Without coordinates this always returns null (never throws), and getLocation.js falls back to IP.
 * With coordinates but no place name, the coordinates are still returned and the names left empty:
 * the coordinates are right and should not be thrown away with the names.
 */

// Timeout of the location itself. Better to fail early and use IP than to hold up a new note here.
// CoreLocationCLI normally answers in 0.3 seconds; 6 leaves room for waking up and checking permission.
const TIMEOUT_MS = 6000;

// The browser's own timeout starts only once locating begins, so a stuck permission prompt never triggers it.
// A hard timeout around it keeps the promise from hanging forever.
const HARD_TIMEOUT_PADDING_MS = 3000;

// A fix this recent that the system already holds is used as is, without waking the GPS chip.
// User scripts are reloaded on every run and keep no memory cache; this relies on the system's.
const MAX_AGE_MS = 15 * 60 * 1000;

// A diary needs only city accuracy; with high accuracy off it uses wifi and cell towers, usually within a second.
const HIGH_ACCURACY = false;

// Obsidian is a GUI program whose PATH usually lacks /opt/homebrew/bin and /usr/local/bin.
// execFile cannot be relied on to find it through PATH, so try the usual locations one by one.
const CORE_LOCATION_CANDIDATES = [
    "/opt/homebrew/bin/CoreLocationCLI",
    "/usr/local/bin/CoreLocationCLI",
    "/Applications/CoreLocationCLI.app/Contents/MacOS/CoreLocationCLI"
];

// The require Templater gives user scripts returns undefined on mobile instead of throwing,
// but other environments promise nothing, so wrap it anyway.
const nodeModule = (name) => {
    try {
        return typeof require === "function" ? require(name) : null;
    } catch (error) {
        console.warn(`require("${name}") failed:`, error);
        return null;
    }
};

const hasBrowserGeolocation = (tp) => Boolean(
    tp.obsidian.Platform?.isMobileApp
    && typeof navigator !== "undefined"
    && navigator.geolocation
);

const isMac = (tp) => Boolean(
    tp.obsidian.Platform?.isDesktopApp && tp.obsidian.Platform?.isMacOS
);

const coreLocationBin = () => {
    const fs = nodeModule("fs");
    if (!fs) return null;

    for (const candidate of CORE_LOCATION_CANDIDATES) {
        try {
            if (fs.existsSync(candidate)) return candidate;
        } catch (error) {
            console.warn(`Checking ${candidate} failed:`, error);
        }
    }

    return null;
};

const getBrowserPosition = () => new Promise((resolve, reject) => {
    let settled = false;

    const settle = (fn, value) => {
        if (settled) return;
        settled = true;
        fn(value);
    };

    const hardTimeout = setTimeout(
        () => settle(reject, new Error("Geolocation never called back")),
        TIMEOUT_MS + HARD_TIMEOUT_PADDING_MS
    );

    navigator.geolocation.getCurrentPosition(
        (position) => {
            clearTimeout(hardTimeout);
            settle(resolve, {
                latitude: position.coords.latitude,
                longitude: position.coords.longitude,
                accuracyMeters: position.coords.accuracy
            });
        },
        (error) => {
            clearTimeout(hardTimeout);
            settle(reject, error);
        },
        {
            enableHighAccuracy: HIGH_ACCURACY,
            timeout: TIMEOUT_MS,
            maximumAge: MAX_AGE_MS
        }
    );
});

// CoreLocationCLI's numeric fields are all strings; convert them here.
const parseCoreLocation = (stdout) => {
    const line = String(stdout ?? "")
        .split("\n")
        .map((value) => value.trim())
        .find(Boolean);

    if (!line) throw new Error("CoreLocationCLI returned nothing");

    const data = JSON.parse(line);
    const latitude = Number(data.latitude);
    const longitude = Number(data.longitude);

    if (!Number.isFinite(latitude) || !Number.isFinite(longitude)) {
        throw new Error("CoreLocationCLI returned no usable coordinates");
    }

    const accuracy = Number(data.h_accuracy);

    return {
        latitude,
        longitude,
        // An h_accuracy of -1 means the value is invalid.
        accuracyMeters: Number.isFinite(accuracy) && accuracy >= 0 ? accuracy : null
    };
};

/**
 * CoreLocationCLI --json prints one line of JSON and exits; --watch is not needed.
 *
 * It reverse geocodes too, but gives locality="Epping" and administrativeArea="NSW", which do
 * not match the "Sydney" / "New South Wales" of the mobile path. Both devices write the same
 * frontmatter, so take only the coordinates here and leave all names to reverseGeocode.
 */
const getCoreLocation = (bin) => new Promise((resolve, reject) => {
    const childProcess = nodeModule("child_process");

    if (!childProcess) {
        reject(new Error("child_process unavailable"));
        return;
    }

    childProcess.execFile(
        bin,
        ["--json"],
        { timeout: TIMEOUT_MS, killSignal: "SIGKILL" },
        (error, stdout, stderr) => {
            // It fails when System Settings grants no location permission; falling back to IP is right then.
            if (error) {
                reject(new Error(String(stderr ?? "").trim() || error.message));
                return;
            }

            try {
                resolve(parseCoreLocation(stdout));
            } catch (parseError) {
                reject(parseError);
            }
        }
    );
});

module.exports = async function getDeviceLocation(tp, requestJson) {
    let coordinates = null;

    try {
        if (hasBrowserGeolocation(tp)) {
            coordinates = await getBrowserPosition();
        } else if (isMac(tp)) {
            const bin = coreLocationBin();
            if (!bin) return null;

            coordinates = await getCoreLocation(bin);
        }
    } catch (error) {
        console.warn("Device location lookup failed:", error);
        return null;
    }

    // Windows and Linux end up here: they have no way to locate the device.
    if (!coordinates) return null;

    const place = await tp.user.reverseGeocode(
        tp,
        requestJson,
        coordinates.latitude,
        coordinates.longitude
    );

    // When place is null, every name stays empty and the coordinates are still returned.
    return {
        city: "",
        locality: "",
        region: "",
        country: "",
        countryCode: "",
        ...place,
        ...coordinates
    };
};
