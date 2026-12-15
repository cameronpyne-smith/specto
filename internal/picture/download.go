package picture

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

const MaxDownload = 32 << 20

func Download(ctx context.Context, client *http.Client, url string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", "specto")
	request.Header.Set("Accept", "image/png,image/jpeg,image/gif,image/webp,*/*;q=0.5")
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("cannot reach the image host: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the image host answered %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, MaxDownload+1))
	if err != nil {
		return nil, fmt.Errorf("the image download was cut short: %w", err)
	}
	if len(data) > MaxDownload {
		return nil, fmt.Errorf("the image is larger than %d MB", MaxDownload>>20)
	}
	return data, nil
}
