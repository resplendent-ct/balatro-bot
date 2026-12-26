-- src/lua/endpoints/sell.lua

-- ==========================================================================
-- Sell Endpoint Params
-- ==========================================================================

---@class Request.Endpoint.Sell.Params
---@field joker integer? 0-based index of joker to sell
---@field consumable integer? 0-based index of consumable to sell

-- ==========================================================================
-- Sell Endpoint
-- ==========================================================================

---@type Endpoint
return {

  name = "sell",

  description = "Sell a joker or consumable from player inventory",

  schema = {
    joker = {
      type = "integer",
      required = false,
      description = "0-based index of joker to sell",
    },
    consumable = {
      type = "integer",
      required = false,
      description = "0-based index of consumable to sell",
    },
  },

  requires_state = { G.STATES.SELECTING_HAND, G.STATES.SHOP, G.STATES.SMODS_BOOSTER_OPENED, G.STATES.BLIND_SELECT },

  ---@param args Request.Endpoint.Sell.Params
  ---@param send_response fun(response: Response.Endpoint)
  execute = function(args, send_response)
    sendDebugMessage("Init sell()", "BB.ENDPOINTS")

    -- Validate exactly one parameter is provided
    local param_count = (args.joker and 1 or 0) + (args.consumable and 1 or 0)
    if param_count == 0 then
      send_response({
        message = "Must provide exactly one of: joker or consumable",
        name = BB_ERROR_NAMES.BAD_REQUEST,
      })
      return
    elseif param_count > 1 then
      send_response({
        message = "Can only sell one item at a time",
        name = BB_ERROR_NAMES.BAD_REQUEST,
      })
      return
    end

    -- Determine which type to sell and validate existence
    local source_array, pos, sell_type

    if args.joker then
      -- Validate G.jokers exists and has cards
      if not G.jokers or not G.jokers.config or G.jokers.config.card_count == 0 then
        send_response({
          message = "No jokers available to sell",
          name = BB_ERROR_NAMES.NOT_ALLOWED,
        })
        return
      end
      source_array = G.jokers.cards
      pos = args.joker + 1 -- Convert to 1-based
      sell_type = "joker"
    else -- args.consumable
      -- Validate G.consumeables exists and has cards
      if not G.consumeables or not G.consumeables.config or G.consumeables.config.card_count == 0 then
        send_response({
          message = "No consumables available to sell",
          name = BB_ERROR_NAMES.NOT_ALLOWED,
        })
        return
      end
      source_array = G.consumeables.cards
      pos = args.consumable + 1 -- Convert to 1-based
      sell_type = "consumable"
    end

    -- Validate card exists at index
    if not source_array[pos] then
      send_response({
        message = "Index out of range for " .. sell_type .. ": " .. (pos - 1),
        name = BB_ERROR_NAMES.BAD_REQUEST,
      })
      return
    end

    local card = source_array[pos]

    -- Respect the same locks and Eternal restrictions as a manual sale.
    if not card:can_sell_card() then
      send_response({ message = "Card cannot be sold now", name = BB_ERROR_NAMES.NOT_ALLOWED })
      return
    end
    local initial_state = G.STATE
    local card_id = card.sort_id

    -- Log what we're selling
    local item_name = card.ability and card.ability.name or "Unknown"
    sendDebugMessage(string.format("Selling %s '%s' for $%d", sell_type, item_name, card.sell_cost), "BB.ENDPOINTS")

    -- Create mock UI element for G.FUNCS.sell_card
    local mock_element = {
      config = {
        ref_table = card,
      },
    }

    -- Call the game function to trigger sell
    G.FUNCS.sell_card(mock_element)

    -- Wait for sell completion with comprehensive verification
    G.E_MANAGER:add_event(Event({
      trigger = "condition",
      blocking = false,
      func = function()
        -- A sale may also create a Joker (Invisible Joker) or trigger a payout.
        -- Count and money deltas are not reliable completion signals.
        local current_area = sell_type == "joker" and G.jokers or G.consumeables
        if not current_area or not current_area.cards then return false end
        for _, c in ipairs(current_area.cards) do
          if c == card or (card_id and c.sort_id == card_id) then return false end
        end
        if G.STATE == initial_state and G.STATE_COMPLETE and not G.CONTROLLER.locked then
          sendDebugMessage("Return sell()", "BB.ENDPOINTS")
          send_response(BB_GAMESTATE.get_gamestate())
          return true
        end

        return false
      end,
    }))
  end,
}
