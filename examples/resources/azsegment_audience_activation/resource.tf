# Send "Audience Entered" and "Audience Exited" events, enriched with two profile traits.
resource "azsegment_audience_activation" "talon" {
  for_each = toset(["Audience Entered", "Audience Exited"])

  space_id        = azsegment_audience_destination.talon.space_id
  audience_id     = azsegment_audience_destination.talon.audience_id
  connection_id   = azsegment_audience_destination.talon.id
  activation_type = each.key
  activation_name = each.key

  profile_properties = ["az_loyalty_id", "aov_incl_taxes", "locale"]
}
