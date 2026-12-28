const briefs = [
 ["EN", "Remind customers in Istanbul who added something to their cart in the last 30 days but didn't buy. 30% off."],
 ["ES", "Envía un recordatorio a los clientes de Estambul que añadieron productos al carrito en los últimos 30 días pero no compraron."],
 ["DE", "Kunden aus Istanbul, die in den letzten 30 Tagen etwas in den Warenkorb gelegt, aber nichts gekauft haben"],
 ["AR", "أرسل تذكيرًا لعملاء إسطنبول الذين أضافوا منتجات إلى السلة خلال آخر 30 يومًا ولم يشتروا"],
 ["EN kategori", "Customers in Izmir who bought shoes at least twice in the last 3 months"],
 ["ES desteklenmeyen", "Mujeres de 25 a 35 años que compraron cosméticos en el último mes"],
 ["karışık", "Ankara'daki new members, son 30 gün içinde join olanlar"],
];
(async () => {
  const out = await Promise.all(briefs.map(async ([l, brief]) => {
    const r = await fetch('http://127.0.0.1:18081/segments/compose', { method: 'POST', body: JSON.stringify({ brief }) });
    return [l, r.status, await r.json()];
  }));
  for (const [l, s, b] of out) console.log(`[${l}] ${s}\n  ${briefs.find(b => b[0] === l)[1]}\n  ${JSON.stringify(b.rule?.conditions ?? b)}\n  unsupported ${JSON.stringify(b.unsupported)} total ${b.audience?.total}`);
})();
