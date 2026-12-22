<%*
/**
 * Location and weather need the network, and waiting would make creation take seconds. Only empty
 * properties are written here, so the note appears at once; backfillLocationWeather fills them in later with
 * processFrontMatter, which changes only properties, never the body. Deliberately not awaited.
 */

const folder = tp.file.folder(true);
tp.user.backfillLocationWeather(tp, `${folder}/${tp.file.title}.md`);
-%>
---
createdAt: <% tp.date.now("YYYY-MM-DDTHH:mm:ssZ") %>
coordinates: ""
country: ""
region: ""
city: ""
locality: ""
temperature:
weather: ""
weatherNote: ""
tags: []

---
