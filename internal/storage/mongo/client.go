package mongo

import (
	"context"
	"time"

	"github.com/kamva/mgm/v3"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Client struct {
	db *mongo.Database
}

func NewClient(mongoURI string, mongoDBName string) (*Client, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	clientOpts := options.Client().
		ApplyURI(mongoURI).
		SetAppName("relay").
		SetConnectTimeout(60 * time.Second)

		// connect to the MongoDB server
	client, err := mongo.Connect(clientOpts)
	if err != nil {
		return nil, err
	}

	// verify the connection
	if err := client.Ping(ctx, nil); err != nil {
		return nil, err
	}

	return &Client{db: client.Database(mongoDBName)}, nil
}

func (c *Client) Database() *mongo.Database {
	return c.db
}

func (c *Client) Collection(model mgm.Model) *mgm.Collection {
	return mgm.NewCollection(c.db, mgm.CollName(model))
}

func (c *Client) Close(ctx context.Context) error {
	return c.db.Client().Disconnect(ctx)
}
