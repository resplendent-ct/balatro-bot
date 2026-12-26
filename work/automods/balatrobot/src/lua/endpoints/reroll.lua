-- src/lua/endpoints/reroll.lua

-- ==========================================================================
-- Reroll Endpoint Params
-- ==========================================================================

---@class Request.Endpoint.Reroll.Params

-- ==========================================================================
-- Reroll Endpoint
-- ==========================================================================

---@type Endpoint
return {

  name = "reroll",

  description = "Reroll to update the cards in the shop area",

  schema = { boss = { type="boolean", required=false, description="Use the Boss reroll voucher" } },

  requires_state = { G.STATES.SHOP, G.STATES.BLIND_SELECT },

  ---@param _ Request.Endpoint.Reroll.Params
  ---@param send_response fun(response: Response.Endpoint)
  execute = function(params, send_response)
    if params and params.boss then
      local v=G.GAME.used_vouchers or {}
      local reset=G.GAME.round_resets or {}
      local available=G.GAME.dollars-(G.GAME.bankrupt_at or 0)
      local licensed=v.v_retcon or (v.v_directors_cut and not reset.boss_rerolled)
      if G.STATE~=G.STATES.BLIND_SELECT or not G.blind_select_opts or not G.STATE_COMPLETE
        or G.CONTROLLER.locked or not licensed or available<10 or G.from_boss_tag then
        send_response({message="Boss reroll is unavailable",name=BB_ERROR_NAMES.NOT_ALLOWED})
        return
      end
      local before=G.GAME.dollars
      G.FUNCS.reroll_boss()
      G.E_MANAGER:add_event(Event({
        trigger="condition", blocking=false,
        func=function()
          if G.STATE~=G.STATES.BLIND_SELECT or not G.STATE_COMPLETE or not G.blind_select_opts
            or G.GAME.dollars==before or G.CONTROLLER.locked or (G.CONTROLLER.locks or {}).boss_reroll then
            return false
          end
          send_response(BB_GAMESTATE.get_gamestate())
          return true
        end,
      }))
      return
    end
    if G.STATE~=G.STATES.SHOP then
      send_response({message="Shop reroll is unavailable",name=BB_ERROR_NAMES.NOT_ALLOWED})
      return
    end
    -- Check affordability (accounting for Credit Card joker via bankrupt_at)
    local reroll_cost = G.GAME.current_round and G.GAME.current_round.reroll_cost or 0
    local available_money = G.GAME.dollars - G.GAME.bankrupt_at

    if reroll_cost > 0 and available_money < reroll_cost then
      send_response({
        message = "Not enough dollars to reroll. Available: " .. available_money .. ", Required: " .. reroll_cost,
        name = BB_ERROR_NAMES.NOT_ALLOWED,
      })
      return
    end

    -- Log reroll with cost and money
    sendDebugMessage(string.format("Rerolling shop (cost=$%d, money=$%d)", reroll_cost, G.GAME.dollars), "BB.ENDPOINTS")
    G.FUNCS.reroll_shop(nil)

    -- Wait for shop state to confirm reroll completed
    G.E_MANAGER:add_event(Event({
      trigger = "condition",
      blocking = false,
      func = function()
        local done = G.STATE == G.STATES.SHOP
        if done then
          sendDebugMessage(string.format("Return reroll() money=$%d", G.GAME.dollars), "BB.ENDPOINTS")
          send_response(BB_GAMESTATE.get_gamestate())
        end
        return done
      end,
    }))
  end,
}
