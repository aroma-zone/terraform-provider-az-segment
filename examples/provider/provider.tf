terraform {
  required_providers {
    azsegment = {
      source  = "aroma-zone/az-segment"
      version = "~> 0.1"
    }
  }
}

# Same credentials as the segmentio/segment provider. Recommended: environment variables.
#   export PUBLIC_API_TOKEN="..."
#   export PUBLIC_API_URL="https://eu1.api.segmentapis.com"   # workspace hosted in the EU
provider "azsegment" {
  url = "https://eu1.api.segmentapis.com"
}
