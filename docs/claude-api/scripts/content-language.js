// Checks that the texts are written in the language of the brief.
const repeats = 6;
const briefs = [
 ["EN", "Remind customers who left something in their cart that it is still waiting. 10% off with code CART10. Playful tone."],
 ["EN", "Announce our new shoe collection to all customers in Istanbul."],
 ["DE", "Erinnere Kunden in Ankara an ihren Warenkorb, 15% Rabatt."],
 ["ES", "Anuncia a todos los clientes las rebajas de verano con un 20% de descuento."],
 ["TR", "Sepetinde ürün bırakanlara %10 indirim hatırlat, kod CART10."],
 ["TR", "Tüm müşterilere yeni sezonu duyur. Mesajlar İngilizce olsun."],
];
const words = {
  TR: /(?<!\p{L})(ve|bir|için|seni|sizi|sepet\p{L}*|yeni|indirim\p{L}*)(?!\p{L})/giu,
  EN: /(?<!\p{L})(the|and|your|you|our|is|are|for|new)(?!\p{L})/giu,
  DE: /(?<!\p{L})(der|die|das|und|dein\p{L}*|ihr\p{L}*|auf|noch|sie)(?!\p{L})/giu,
  ES: /(?<!\p{L})(el|la|las|los|de|en|un|para|con|tu)(?!\p{L})/giu,
};
const languageOf = (text) => Object.entries(words)
  .map(([name, pattern]) => [name, (text.match(pattern) ?? []).length])
  .sort((a, b) => b[1] - a[1])[0][0];

async function write(brief, language) {
  const response = await fetch('http://127.0.0.1:18081/content/compose', {
    method: 'POST', body: JSON.stringify({ brief, rule: { conditions: [] }, language: language.toLowerCase(), main_language: language.toLowerCase() }),
  });
  const draft = (await response.text()).match(/^event: draft\ndata: (.*)$/m);
  return draft && JSON.parse(draft[1]).content;
}

(async () => {
  let right = 0, calls = 0;
  for (const [language, brief] of briefs) {
    const written = await Promise.all(Array.from({ length: repeats }, () => write(brief, language)));
    const found = written.map((c) => (c ? languageOf(Object.values(c).join(' ')) : 'ERROR'));
    calls += repeats;
    right += found.filter((f) => f === language).length;
    console.log(`\n[${language}] ${brief}\n  ${found.join(' ')}`);
    for (const c of written) console.log(`  sms: ${c?.sms}`);
  }
  console.log(`\nTOTAL ${right}/${calls} in the expected language`);
})();
