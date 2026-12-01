package cache

import (
	"context"
	"fmt"
	"log"
	"os"

	"github.com/redis/go-redis/v9"
)

var RDB *redis.Client
var Ctx = context.Background()

func InitRedis() {
	host := os.Getenv("REDIS_HOST")
	if host == "" {
		host = "hospital-redis"
	}
	port := os.Getenv("REDIS_PORT")
	if port == "" {
		port = "6379"
	}

	RDB = redis.NewClient(&redis.Options{
		Addr: fmt.Sprintf("%s:%s", host, port),
	})

	if _, err := RDB.Ping(Ctx).Result(); err != nil {
		log.Fatalf("Could not connect to Redis at %s:%s: %v", host, port, err)
	}
	log.Println("Connected to Redis successfully via DNS:", host)
}
