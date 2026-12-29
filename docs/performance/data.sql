-- 500,000 customers for the measurements, after the migrations up to 00007.
SET synchronous_commit = off;
INSERT INTO customers (first_name,last_name,email,phone,city,created_at)
SELECT 'Ad'||(n%200), 'Soyad'||(n%300), n||'@x.test', n::text, (ARRAY['İstanbul','İstanbul','İstanbul','Ankara','Ankara','İzmir','Bursa','Adana','Konya','Muğla','Trabzon','Samsun'])[1+n%12], now()-make_interval(days=>n%1000)
FROM generate_series(1,500000) n;
INSERT INTO products (name,category,price_kurus) SELECT 'Ürün'||n, (ARRAY['Ayakkabı','Giyim','Elektronik','Kozmetik','Ev'])[1+n%5], 10000 FROM generate_series(1,50) n;
INSERT INTO channel_consents (customer_id,channel,granted) SELECT id, ch, random()<0.7 FROM customers, (VALUES ('sms'),('email')) v(ch);
CREATE TEMP TABLE p AS SELECT id, row_number() OVER () rn FROM products;
INSERT INTO orders (customer_id,ordered_at) SELECT c.id, now()-random()*interval '365 days' FROM customers c, generate_series(1,3) g WHERE random()<0.6;
INSERT INTO order_items (order_id,product_id,quantity,unit_price_kurus) SELECT o.id, p.id, 1, 10000 FROM (SELECT id, 1+floor(random()*49)::int r FROM orders) o JOIN p ON p.rn IN (o.r, o.r+1);
INSERT INTO carts (customer_id) SELECT id FROM customers WHERE random()<0.7;
INSERT INTO cart_items (cart_id,product_id,quantity,added_at) SELECT k.id, p.id, 1, now()-random()*interval '200 days' FROM (SELECT id, 1+floor(random()*49)::int r FROM carts) k JOIN p ON p.rn IN (k.r, k.r+1);
VACUUM ANALYZE;
