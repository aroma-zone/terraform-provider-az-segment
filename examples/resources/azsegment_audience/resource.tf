# Free shipping cohort: customers whose average order value is below 18 €.
# The key (po_free_shipping_w_1_19: Segment splits letters and digits) is derived from the name at
# creation and never changes.
resource "azsegment_audience" "free_shipping_19" {
  space_id    = "spa_avL4vykqzKToagU9es5Tj1"
  name        = "PO Free shipping W1 19"
  description = "Personalized offers wave 1: AOV < 18 €, free shipping from 19 €"
  query       = "trait('aov_incl_taxes') < 18"
  enabled     = false # computed (and sent to its activations) only once enabled
}

output "audience_key" {
  value = azsegment_audience.free_shipping_19.key
}
