# Average order value over the last year, kept on each profile as aov_incl_taxes.
# Segment answers 403 on the computed-traits API until it enables it for the workspace.
resource "azsegment_computed_trait" "aov" {
  space_id    = "spa_avL4vykqzKToagU9es5Tj1"
  name        = "AOV incl taxes"
  description = "Average order value (incl. taxes) over 365 days"
  query       = "event('Order Completed').within(365 days).avg(property('total'))"
  enabled     = false

  # Options are set at creation only: changing one replaces the trait.
  include_historical_data = true
}
