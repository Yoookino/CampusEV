package db

import (
	"context"
	"fmt"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

const versionWeatherExpire = "m_weather_expire"

func weatherExpirePending() bson.M {
	return bson.M{"expire_at": bson.M{"$exists": false}}
}

func weatherExpireVersion() Version {
	return Version{
		ID:          versionWeatherExpire,
		Collections: []string{"ev_weather"},
		Apply:       applyWeatherExpire,
		Pending:     map[string]bson.M{"ev_weather": weatherExpirePending()},
	}
}

func applyWeatherExpire(ctx context.Context, db *store.DB, run *Run) error {
	pending := weatherExpirePending()
	for {
		docs, err := run.NextBatch(ctx, "ev_weather", pending)
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		blocked := false
		for _, doc := range docs {
			date := store.Str(doc, "weather_date")
			exp, err := biz.WeatherExpireAt(date)
			if err != nil {
				if logErr := run.LogAnomaly(doc["_id"], fmt.Sprintf("天气日期无法解析: %s", date)); logErr != nil {
					return logErr
				}
				blocked = true
				continue
			}
			if err := conditionalUpdate(ctx, db, "ev_weather",
				bson.M{"_id": doc["_id"], "expire_at": bson.M{"$exists": false}},
				bson.M{"$set": bson.M{"expire_at": exp}},
			); err != nil {
				return err
			}
		}
		if blocked {
			return fmt.Errorf("天气到期回填仍有无法解析的日期")
		}
		if err := run.MarkBatch(docs); err != nil {
			return err
		}
	}
}

func conditionalUpdate(ctx context.Context, db *store.DB, coll string, filter, update bson.M) error {
	res, err := db.C(coll).UpdateOne(ctx, filter, update)
	if err != nil {
		return err
	}
	_ = res.MatchedCount
	return nil
}
