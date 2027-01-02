// Package shop puts the shoppers of the eval into a real database, so an
// answer of the model goes through the same queries as in the application.
package shop

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"smart-campaign-composer/internal/account"
	"smart-campaign-composer/internal/campaign"
	"smart-campaign-composer/internal/content"
	"smart-campaign-composer/internal/delivery"
	"smart-campaign-composer/internal/eval"
	"smart-campaign-composer/internal/postgres"
	"smart-campaign-composer/internal/segment"
)

const (
	connections = 4
	claimAtOnce = 1000
	kurusPerTRY = 100
	closingTime = 10 * time.Second
)

// draft is never read by anybody. Only its recipients matter.
var draft = campaign.Draft{Texts: []campaign.Text{{
	Language: "tr", Variant: content.A, Content: content.Content{SMS: "Selam", EmailSubject: "Selam", EmailBody: "Selam"},
}}}

// Shop is a database of its own on a given server. It is not safe for several
// deliveries at the same time.
type Shop struct {
	server *pgx.Conn
	name   string
	pool   *pgxpool.Pool
	user   account.UserID
	// shopperOf finds the shopper by the ID, the phone number or the email.
	shopperOf map[string]string
}

// Open creates a new database next to the one in the URL and touches no other.
func Open(ctx context.Context, serverURL string) (*Shop, error) {
	shoppers, err := eval.LoadShoppers()
	if err != nil {
		return nil, err
	}
	server, err := pgx.Connect(ctx, serverURL)
	if err != nil {
		return nil, fmt.Errorf("connect to postgres: %w", err)
	}
	s := &Shop{server: server, name: fmt.Sprintf("eval_%d", time.Now().UnixNano()), shopperOf: map[string]string{}}
	if _, err := server.Exec(ctx, "CREATE DATABASE "+s.name); err != nil {
		server.Close(ctx)
		return nil, fmt.Errorf("create database: %w", err)
	}
	if err := s.fill(ctx, serverURL, shoppers); err != nil {
		return nil, errors.Join(err, s.Close())
	}
	return s, nil
}

// Close removes the database, also after the eval was interrupted.
func (s *Shop) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), closingTime)
	defer cancel()
	if s.pool != nil {
		s.pool.Close()
	}
	_, err := s.server.Exec(ctx, "DROP DATABASE "+s.name)
	return errors.Join(err, s.server.Close(ctx))
}

func (s *Shop) fill(ctx context.Context, serverURL string, shoppers []eval.Shopper) error {
	databaseURL, err := url.Parse(serverURL)
	if err != nil {
		return fmt.Errorf("read database url: %w", err)
	}
	databaseURL.Path = "/" + s.name

	migrator, err := postgres.NewMigrator(databaseURL.String())
	if err != nil {
		return err
	}
	defer migrator.Close()
	if _, err := migrator.Up(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if s.pool, err = postgres.Connect(ctx, databaseURL.String(), connections); err != nil {
		return err
	}
	const addUser = `INSERT INTO users (username, name, role, password_hash) VALUES ('eval', 'Eval', 'approver', '') RETURNING id::text`
	if err := s.pool.QueryRow(ctx, addUser).Scan(&s.user); err != nil {
		return fmt.Errorf("add user: %w", err)
	}
	if _, err := postgres.InsertSeed(ctx, s.pool, s.datasetOf(shoppers, time.Now())); err != nil {
		return fmt.Errorf("insert shoppers: %w", err)
	}
	return s.prepareSpecialCases(ctx, shoppers)
}

// prepareSpecialCases deletes some shoppers and remembers who will withdraw.
func (s *Shop) prepareSpecialCases(ctx context.Context, shoppers []eval.Shopper) error {
	if _, err := s.pool.Exec(ctx, `CREATE TABLE withdrawals (customer_id uuid, channel text)`); err != nil {
		return fmt.Errorf("create withdrawals: %w", err)
	}
	for i, shopper := range shoppers {
		if shopper.Deleted {
			if _, err := postgres.NewCustomers(s.pool).Delete(ctx, newID(customerKind, i).String()); err != nil {
				return err
			}
		}
		for _, channel := range shopper.Withdraws {
			if _, err := s.pool.Exec(ctx, `INSERT INTO withdrawals VALUES ($1, $2)`, newID(customerKind, i), channel); err != nil {
				return fmt.Errorf("remember withdrawal: %w", err)
			}
		}
	}
	return nil
}

func (s *Shop) Select(ctx context.Context, rule segment.Rule) ([]string, error) {
	ids, err := postgres.NewSegments(s.pool).ListCustomers(ctx, rule)
	if err != nil {
		return nil, err
	}
	return s.shoppersOf(ids)
}

func (s *Shop) Deliver(ctx context.Context, rule segment.Rule) (eval.Delivery, error) {
	delivered := eval.Delivery{Queued: map[delivery.Channel][]string{}, Sent: map[delivery.Channel][]string{}}
	campaignID, err := s.approve(ctx, rule)
	if errors.Is(err, campaign.ErrNoRecipients) {
		return delivered, nil
	}
	if err != nil {
		return eval.Delivery{}, err
	}
	for _, channel := range delivery.Channels {
		if delivered.Queued[channel], err = s.listQueued(ctx, campaignID, channel); err != nil {
			return eval.Delivery{}, err
		}
	}

	if err := s.setWithdrawn(ctx, true); err != nil {
		return eval.Delivery{}, err
	}
	for _, channel := range delivery.Channels {
		if delivered.Sent[channel], err = s.takeMessages(ctx, channel); err != nil {
			return eval.Delivery{}, err
		}
	}
	return delivered, s.setWithdrawn(ctx, false)
}

// approve returns the ID of a campaign whose messages are all in the queue.
func (s *Shop) approve(ctx context.Context, rule segment.Rule) (string, error) {
	campaigns := postgres.NewCampaigns(s.pool)
	wanted := draft
	wanted.Rule = rule
	origin := campaign.Origin{Brief: "eval", Language: "tr", Unsupported: []segment.Gap{}}
	created, err := campaigns.Create(ctx, s.user, origin, wanted)
	if err != nil {
		return "", err
	}
	if _, err := campaigns.Approve(ctx, created.ID, s.user, campaign.Approval{Version: created.Version}); err != nil {
		return "", err
	}
	for {
		prepared, err := postgres.NewMessages(s.pool).Prepare(ctx)
		if err != nil || prepared.Messages == 0 {
			return created.ID, err
		}
	}
}

// listQueued shows what the approval alone has decided.
func (s *Shop) listQueued(ctx context.Context, campaignID string, channel delivery.Channel) ([]string, error) {
	const query = `SELECT customer_id::text FROM messages WHERE campaign_id = $1 AND channel = $2 ORDER BY customer_id`
	rows, err := s.pool.Query(ctx, query, campaignID, channel)
	if err != nil {
		return nil, fmt.Errorf("list queued messages: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list queued messages: %w", err)
	}
	return s.shoppersOf(ids)
}

func (s *Shop) setWithdrawn(ctx context.Context, withdrawn bool) error {
	const query = `
		UPDATE channel_consents consent SET granted = NOT $1
		FROM withdrawals w WHERE w.customer_id = consent.customer_id AND w.channel = consent.channel`
	if _, err := s.pool.Exec(ctx, query, withdrawn); err != nil {
		return fmt.Errorf("change consents: %w", err)
	}
	return nil
}

// takeMessages returns whose messages a worker would hand to the provider.
func (s *Shop) takeMessages(ctx context.Context, channel delivery.Channel) ([]string, error) {
	var addresses []string
	for {
		batch, err := postgres.NewMessages(s.pool).Claim(ctx, channel, claimAtOnce)
		if err != nil {
			return nil, err
		}
		if len(batch.Messages)+len(batch.Skipped) == 0 {
			return s.shoppersOf(addresses)
		}
		for _, message := range batch.Messages {
			addresses = append(addresses, message.To)
		}
	}
}

func (s *Shop) shoppersOf(keys []string) ([]string, error) {
	shoppers := make([]string, len(keys))
	for i, key := range keys {
		shopper, known := s.shopperOf[key]
		if !known {
			return nil, fmt.Errorf("no shopper has the ID or the address %q", key)
		}
		shoppers[i] = shopper
	}
	return shoppers, nil
}

// kind keeps the IDs of different tables apart.
type kind byte

const (
	customerKind kind = iota + 1
	productKind
	cartKind
	orderKind
)

func newID(k kind, number int) pgtype.UUID {
	id := pgtype.UUID{Valid: true}
	id.Bytes[0] = byte(k)
	id.Bytes[14], id.Bytes[15] = byte(number>>8), byte(number)
	return id
}
