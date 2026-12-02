package cache

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type TestObject struct {
	ID string
}

func TestCache(t *testing.T) {
	testCache := Default()
	bucket := BucketName("testBucket")
	key := "testKey"
	object := TestObject{"1234"}

	err := testCache.Set(bucket, key, object)
	assert.ErrorIs(t, err, ErrDisabled)

	err = testCache.Get(bucket, key, nil)
	assert.ErrorIs(t, err, ErrDisabled)

	testCache.Enable(true)

	err = testCache.Set(bucket, key, object)
	require.NoError(t, err)

	var out TestObject
	err = testCache.Get(bucket, key, &out)
	require.NoError(t, err)
	assert.Equal(t, object, out)

	err = testCache.Get(bucket, key+"5", &out)
	assert.ErrorIs(t, err, ErrEntryNotFound)

	err = testCache.Delete(bucket, key)
	require.NoError(t, err)

	err = testCache.Get(bucket, key, &out)
	assert.ErrorIs(t, err, ErrEntryNotFound, "deleted entry should return ErrEntryNotFound")

	err = testCache.Set(bucket, key, object)
	require.NoError(t, err, "Set after Delete should succeed")

	err = testCache.Get(bucket, key, &out)
	require.NoError(t, err, "Get after re-Set should succeed")
	assert.Equal(t, object, out)

	testCache.Enable(false)

	err = testCache.Delete(bucket, key)
	assert.ErrorIs(t, err, ErrDisabled)

	err = testCache.Set(bucket, key, object)
	assert.ErrorIs(t, err, ErrDisabled)

	err = testCache.Get(bucket, key, nil)
	assert.ErrorIs(t, err, ErrDisabled)
}

func TestCacheDel(t *testing.T) {
	testCache := Default()
	bucket := BucketName("testBucket")
	key := "delKey"
	object := TestObject{"5678"}

	t.Run("disabled", func(t *testing.T) {
		testCache.Enable(false)
		err := testCache.Del(bucket, key)
		assert.ErrorIs(t, err, ErrDisabled)
	})

	t.Run("missing key", func(t *testing.T) {
		testCache.Enable(true)
		defer testCache.Enable(false)
		err := testCache.Del(bucket, "nonexistent")
		assert.ErrorIs(t, err, ErrEntryNotFound)
	})

	t.Run("existing key is removed", func(t *testing.T) {
		testCache.Enable(true)
		defer testCache.Enable(false)

		require.NoError(t, testCache.Set(bucket, key, object))

		var out TestObject
		require.NoError(t, testCache.Get(bucket, key, &out))

		require.NoError(t, testCache.Del(bucket, key))

		err := testCache.Get(bucket, key, &out)
		assert.ErrorIs(t, err, ErrEntryNotFound)
	})
}
