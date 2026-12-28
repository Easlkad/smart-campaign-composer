// [brief, expected condition types besides city]
const cases = [
  ["Son 1 ayda kozmetik alanlara parfüm indirimi", "orders"],
  ["Geçen ay elektronik ürün alan müşterilere aksesuar öner", "orders"],
  ["Son 45 günde spor ürünü satın almış olanlara teşekkür et", "orders"],
  ["Son 3 ayda alışveriş yapan Bursalılara sadakat kuponu", "city,orders"],
  ["Son 2 haftada sepetine giyim ürünü atanlara hatırlatma", "carts"],
  ["Sepetinde ev ürünü bırakıp almayanlara %10 indirim, son 20 gün", "carts,orders"],
];
(async () => {
  let ok = 0, n = 0;
  await Promise.all(cases.flatMap(c => [c, c]).map(async ([brief, want]) => {
    const r = await fetch('http://127.0.0.1:18081/segments/compose', { method: 'POST', body: JSON.stringify({ brief }) });
    const b = await r.json(); n++;
    const got = (b.rule?.conditions ?? []).map(c => c.type).sort().join(',');
    if (got === want) ok++;
    console.log(got === want ? 'OK  ' : 'FAIL', brief, '\n      ', JSON.stringify(b.rule?.conditions ?? b), JSON.stringify(b.unsupported));
  }));
  console.log(`\n${ok}/${n}`);
})();
