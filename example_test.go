package stratakeep_test

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/betulaydurmuss/stratakeep"
)

func Example() {
	db, err := stratakeep.OpenMemory(nil) // or Open("fruit", nil) for a directory
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()

	var b stratakeep.Batch
	b.Put([]byte("fruit/apple"), []byte("green"))
	b.Put([]byte("fruit/pear"), []byte("yellow"))
	if err := db.Write(&b); err != nil { // both or none, and on the disk
		fmt.Println(err)
	}

	lower, upper := stratakeep.Prefix([]byte("fruit/"))
	_ = db.Scan(lower, upper, func(k, v []byte) error {
		fmt.Printf("%s is %s\n", k, v)
		return nil
	})
	_, err = db.Get([]byte("fruit/plum"))
	fmt.Println(errors.Is(err, stratakeep.ErrNotFound))
	// Output:
	// fruit/apple is green
	// fruit/pear is yellow
	// true
}

func ExampleDB_Update() {
	db, err := stratakeep.OpenMemory(nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	defer db.Close()
	for range 3 {
		// If somebody else changes the key meanwhile the function runs again.
		err = db.Update(func(tx *stratakeep.Tx) error {
			old, err := tx.Get([]byte("visits"))
			if err != nil && !errors.Is(err, stratakeep.ErrNotFound) {
				return err
			}
			n, _ := strconv.Atoi(string(old))
			tx.Put([]byte("visits"), strconv.AppendInt(nil, int64(n+1), 10))
			return nil
		})
		if err != nil {
			fmt.Println(err)
		}
	}
	v, _ := db.Get([]byte("visits"))
	fmt.Printf("%s\n", v)
	// Output: 3
}
