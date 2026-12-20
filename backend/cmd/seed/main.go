// Command seed inserts sample catalogue data for local development.
//
//	go run ./cmd/seed
//
// The products below are placeholders taken from the design mockups so the
// storefront has something to render. Replace them with the real catalogue
// through the admin panel; this command is never run against production.
package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ash-0002/utsushi/backend/internal/config"
	"github.com/Ash-0002/utsushi/backend/internal/db"
)

type seedVariant struct {
	colour string
	hex    string
	avail  bool
}

type seedProduct struct {
	slug     string
	category string
	name     string
	desc     string
	material string
	layer    float64
	weight   int
	minutes  int
	dims     string
	heat     int
	paise    int
	leadDays int
	variants []seedVariant
}

var categories = []struct{ slug, name, desc string }{
	{"desk", "Desk", "Things that sit between a keyboard and a wall."},
	{"cable-and-tech", "Cable & tech", "Keeping wires where you left them."},
	{"kitchen", "Kitchen", "Printed in PETG, because a kitchen gets hot."},
	{"home", "Home", "Small objects for the rest of the flat."},
	{"gifts", "Gifts", "Things worth wrapping."},
}

var products = []seedProduct{
	{
		slug: "desk-pen-cup", category: "desk", name: "Desk pen cup",
		desc:     "A weighted pen cup with 2.4 mm walls and a felt-padded base. Printed at 0.24 mm, so the layer lines are visible on the outside by design rather than by accident.",
		material: "PLA+", layer: 0.24, weight: 66, minutes: 242,
		dims: "80 × 80 × 95", heat: 55, paise: 49900, leadDays: 4,
		variants: []seedVariant{
			{"Bone", "#E8E8E3", true}, {"Black", "#1A1A1A", true},
			{"Cyan", "#5AC8E8", true}, {"Slate", "#4A5059", false},
		},
	},
	{
		slug: "cable-clips-set-of-four", category: "cable-and-tech", name: "Cable clips, set of four",
		desc:     "Four adhesive-backed clips sized for a charging cable or a thin USB-C lead. PETG, so they survive a desk in a Noida summer.",
		material: "PETG", layer: 0.20, weight: 12, minutes: 41,
		dims: "22 × 18 × 12", heat: 75, paise: 24900, leadDays: 3,
		variants: []seedVariant{
			{"Bone", "#E8E8E3", true}, {"Black", "#1A1A1A", true}, {"Lime", "#C6F24E", true},
		},
	},
	{
		slug: "phone-stand-angled", category: "desk", name: "Phone stand, angled",
		desc:     "A fixed 62° stand that holds a phone at reading height, with a channel cut for a charging cable to pass through underneath.",
		material: "PLA+", layer: 0.16, weight: 48, minutes: 190,
		dims: "90 × 70 × 105", heat: 55, paise: 39900, leadDays: 4,
		variants: []seedVariant{
			{"Black", "#1A1A1A", true}, {"Cyan", "#5AC8E8", true},
		},
	},
	{
		slug: "headphone-hook", category: "desk", name: "Headphone hook",
		desc:     "Clamps to a desk edge up to 32 mm thick. The arm is wide enough that it does not dent a padded headband.",
		material: "PETG", layer: 0.20, weight: 23, minutes: 108,
		dims: "70 × 40 × 55", heat: 75, paise: 29900, leadDays: 3,
		variants: []seedVariant{
			{"Black", "#1A1A1A", true}, {"Bone", "#E8E8E3", true},
		},
	},
	{
		slug: "cable-comb-six-slot", category: "cable-and-tech", name: "Cable comb, six slot",
		desc:     "Flexible TPU comb that holds six cables in a row behind a monitor. Bends rather than snaps when you pull a cable out in a hurry.",
		material: "TPU", layer: 0.20, weight: 9, minutes: 52,
		dims: "64 × 14 × 10", heat: 70, paise: 19900, leadDays: 5,
		variants: []seedVariant{
			{"Black", "#1A1A1A", true}, {"Lime", "#C6F24E", true},
		},
	},
	{
		slug: "pen-tray-shallow", category: "desk", name: "Pen tray, shallow",
		desc:     "A low tray for the things that otherwise roll off a desk. Sized to sit under a monitor stand.",
		material: "PLA+", layer: 0.20, weight: 34, minutes: 141,
		dims: "180 × 60 × 18", heat: 55, paise: 34900, leadDays: 4,
		variants: []seedVariant{
			{"Bone", "#E8E8E3", true}, {"Rust", "#B8553D", true},
		},
	},
	{
		slug: "measuring-spoon-set", category: "kitchen", name: "Measuring spoon set",
		desc:     "Four nested spoons in PETG, which tolerates a hot wash. Not dishwasher rated — hand wash, warm water.",
		material: "PETG", layer: 0.16, weight: 41, minutes: 176,
		dims: "140 × 45 × 30", heat: 75, paise: 44900, leadDays: 5,
		variants: []seedVariant{
			{"Bone", "#E8E8E3", true}, {"Cyan", "#5AC8E8", true},
		},
	},
}

type demoPost struct{ image, caption string }

var demoPosts = []demoPost{
	{"/reels/laptop-stand.webp", "The 23 mm laptop stand in pink, on a cutting mat"},
	{"/reels/laptop-colours.webp", "The laptop stand in each of its colours"},
	{"/reels/suzuka.webp", "The Suzuka circuit poster, red sun on cream"},
	{"/reels/barcelona.webp", "The Barcelona circuit poster in Catalan colours"},
	{"/reels/arigato.webp", "The arigato thank-you card in washi and vermilion"},
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "seed: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if cfg.IsProduction() {
		return fmt.Errorf("refusing to seed a production database")
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()

	database, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer database.Close()

	return database.InTx(ctx, func(tx pgx.Tx) error {
		ids := map[string]string{}

		for i, c := range categories {
			var id string
			err := tx.QueryRow(ctx, `
				INSERT INTO categories (slug, name, description, position, is_active)
				VALUES ($1, $2, $3, $4, TRUE)
				ON CONFLICT (slug) DO UPDATE
				    SET name = EXCLUDED.name, description = EXCLUDED.description
				RETURNING id`,
				c.slug, c.name, c.desc, i).Scan(&id)
			if err != nil {
				return fmt.Errorf("category %s: %w", c.slug, err)
			}
			ids[c.slug] = id
		}
		fmt.Printf("categories: %d\n", len(categories))

		for i, p := range products {
			var productID string
			err := tx.QueryRow(ctx, `
				INSERT INTO products
				    (slug, category_id, name, description, material, layer_height_mm,
				     weight_g, print_time_minutes, dimensions_mm, heat_limit_c,
				     price_paise, lead_time_days, status, position)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,'active',$13)
				ON CONFLICT (slug) WHERE deleted_at IS NULL DO UPDATE
				    SET name = EXCLUDED.name, description = EXCLUDED.description,
				        price_paise = EXCLUDED.price_paise
				RETURNING id`,
				p.slug, ids[p.category], p.name, p.desc, p.material, p.layer,
				p.weight, p.minutes, p.dims, p.heat, p.paise, p.leadDays, i,
			).Scan(&productID)
			if err != nil {
				return fmt.Errorf("product %s: %w", p.slug, err)
			}

			for j, v := range p.variants {
				_, err := tx.Exec(ctx, `
					INSERT INTO product_variants
					    (product_id, colour_name, colour_hex, is_available, position)
					VALUES ($1,$2,$3,$4,$5)
					ON CONFLICT (product_id, colour_name) DO UPDATE
					    SET is_available = EXCLUDED.is_available`,
					productID, v.colour, v.hex, v.avail, j)
				if err != nil {
					return fmt.Errorf("variant %s/%s: %w", p.slug, v.colour, err)
				}
			}
		}
		fmt.Printf("products:   %d\n", len(products))

		// Sample Instagram posts, only into an empty strip, so re-running the
		// seed never puts back a post the owner deleted or reorders their own.
		// The images are the demo covers shipped under frontend/public/reels.
		var existing int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM instagram_posts`).Scan(&existing); err != nil {
			return fmt.Errorf("count instagram posts: %w", err)
		}
		if existing == 0 {
			for i, p := range demoPosts {
				if _, err := tx.Exec(ctx, `
					INSERT INTO instagram_posts (image_url, link_url, caption, position)
					VALUES ($1, 'https://www.instagram.com/ut5ushi/', $2, $3)`,
					p.image, p.caption, i); err != nil {
					return fmt.Errorf("instagram post %s: %w", p.image, err)
				}
			}
			fmt.Printf("instagram:  %d\n", len(demoPosts))
		}
		fmt.Println("seeded. replace this sample data through the admin panel.")
		return nil
	})
}
