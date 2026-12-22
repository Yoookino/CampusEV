package db

import (
	"context"
	"fmt"

	"campus-ev/internal/biz"
	"campus-ev/internal/store"

	"go.mongodb.org/mongo-driver/bson"
)

const versionWeatherExpire = "m_weather_expire"

func weatherExpireVersion() Version {
	return Version{
		ID:          versionWeatherExpire,
		Collections: []string{"ev_weather"},
		Apply:       applyWeatherExpire,
	}
}

func applyWeatherExpire(ctx context.Context, db *store.DB, run *Run) error {
	resetScanProgress(run)
	for {
		docs, err := run.NextBatch(ctx, "ev_weather", bson.M{"expire_at": bson.M{"$exists": false}})
		if err != nil {
			return err
		}
		if len(docs) == 0 {
			return nil
		}
		for _, doc := range docs {
			date := store.Str(doc, "weather_date")
			exp, err := biz.WeatherExpireAt(date)
			if err != nil {
				if logErr := run.LogAnomaly(doc["_id"], fmt.Sprintf("天气日期无法解析: %s", date)); logErr != nil {
					return logErr
				}
				continue
			}
			_, err = db.C("ev_weather").UpdateOne(ctx,
				bson.M{"_id": doc["_id"], "expire_at": bson.M{"$exists": false}},
				bson.M{"$set": bson.M{"expire_at": exp}},
			)
			if err != nil {
				return err
			}
		}
		if err := run.MarkBatch(docs); err != nil {
			return err
		}
	}
}
