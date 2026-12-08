variable "name" {
  type = string
}

# All rules are in the Default policy group (no group_id), where anchored
# before/after moves are accepted.

resource "netskope_npa_publisher" "test" {
  publisher_name = "${var.name}-publisher"
}

resource "netskope_npa_private_app" "test" {
  private_app_name     = "${var.name}-app"
  private_app_hostname = "192.168.1.100"

  protocols = [
    {
      port     = "443"
      protocol = "tcp"
    }
  ]

  publishers = [
    {
      publisher_id   = tostring(netskope_npa_publisher.test.publisher_id)
      publisher_name = netskope_npa_publisher.test.publisher_name
    }
  ]

  use_publisher_dns       = true
  trust_self_signed_certs = false
}

resource "netskope_npa_rules" "rule_a" {
  rule_name = "${var.name}-rule-a"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_b" {
  rule_name = "${var.name}-rule-b"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_c" {
  rule_name = "${var.name}-rule-c"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_d" {
  rule_name = "${var.name}-rule-d"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_e" {
  rule_name = "${var.name}-rule-e"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_f" {
  rule_name = "${var.name}-rule-f"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

# N1 and N2 are new: created at the bottom, then inserted mid-list.

resource "netskope_npa_rules" "rule_n1" {
  rule_name = "${var.name}-rule-n1"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_n2" {
  rule_name = "${var.name}-rule-n2"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

# Order: A, B, N1, C, D, E, N2, F
resource "netskope_npa_rules_order" "test" {
  rule_ids = [
    netskope_npa_rules.rule_a.id,
    netskope_npa_rules.rule_b.id,
    netskope_npa_rules.rule_n1.id,
    netskope_npa_rules.rule_c.id,
    netskope_npa_rules.rule_d.id,
    netskope_npa_rules.rule_e.id,
    netskope_npa_rules.rule_n2.id,
    netskope_npa_rules.rule_f.id,
  ]
}

# Not in rule_ids. Placed after B once the order is set, so it sits between
# managed rules. The order resource must never PATCH it.
resource "netskope_npa_rules" "rule_unmanaged" {
  rule_name = "${var.name}-rule-unmanaged"
  enabled   = "1"

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = {
    order   = "after"
    rule_id = tonumber(netskope_npa_rules.rule_b.id)
  }

  lifecycle {
    ignore_changes = [rule_order]
  }

  depends_on = [netskope_npa_rules_order.test]
}
