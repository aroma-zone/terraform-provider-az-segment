# Connect the audience to a destination of the space's Engage source.
resource "azsegment_audience_destination" "talon" {
  space_id       = azsegment_audience.free_shipping_19.space_id
  audience_id    = azsegment_audience.free_shipping_19.id
  destination_id = "6b10ed9df87c8f39484d7d62" # segment_destination.<name>.id

  # Identifiers sent with the audience events.
  id_sync = [{ external_id = "az_loyalty_id", strategy = "last" }]

  # Only accepted at creation: a change replaces the connection and its activations.
  connection_settings = jsonencode({
    send_track             = true
    send_identify          = false
    send_group             = false
    audience_entered_event = "Audience Entered"
    audience_exited_event  = "Audience Exited"
  })
}
