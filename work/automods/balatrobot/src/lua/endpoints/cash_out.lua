-- src/lua/endpoints/cash_out.lua

-- ==========================================================================
-- CashOut Endpoint Params
-- ==========================================================================

---@class Request.Endpoint.CashOut.Params

-- ==========================================================================
-- CashOut Endpoint
-- ==========================================================================

---@type Endpoint
return {

  name = "cash_out",

  description = "Cash out and collect round rewards",

  schema = {},

  requires_state = { G.STATES.ROUND_EVAL },

  ---@param _ Request.Endpoint.CashOut.Params
  ---@param send_response fun(response: Response.Endpoint)
  execute = function(_, send_response)
    sendDebugMessage("Init cash_out()", "BB.ENDPOINTS")
    -- After a win the game can display its overlay after the first
    -- ROUND_EVAL snapshot, before the final reward rows are actually ready.
    -- Continue only in response to this explicit cash-out request.
    if G.GAME.won then
      local run=G.GAME
      local turn=G.GAME.round
      local since=love.timer.getTime()
      local ready_frames=0
      BB_GAMESTATE.pending_cash = function()
        if G.GAME ~= run or G.GAME.round~=turn or G.STATE~=G.STATES.ROUND_EVAL then return true end
        local panel=G.OVERLAY_MENU
        if panel and panel.get_UIE_by_ID and panel:get_UIE_by_ID("from_game_won") then
          sendDebugMessage("Continue in endless mode", "BB.ENDPOINTS")
          G.FUNCS.exit_overlay_menu()
          return false
        end
        if love.timer.getTime()-since>10 then
          send_response({message="Cash out is not ready",name=BB_ERROR_NAMES.NOT_ALLOWED})
          return true
        end
        if panel or G.SETTINGS.paused or G.CONTROLLER.locked or not G.round_eval then return false end
        if not G.STATE_COMPLETE or not G.round_eval:get_UIE_by_ID("dollar_blind1") then return false end
        for _,box in pairs(G.I.UIBOX or {}) do
          if box.config and box.config.major==G.round_eval and box:get_UIE_by_ID("cash_out_button") then
            ready_frames=ready_frames+1
            if ready_frames<3 then return false end
            sendDebugMessage("All payout rows ready for current blind", "BB.ENDPOINTS")
            G.FUNCS.cash_out({config={}})
            return true
          end
        end
        return false
      end
    else
      G.FUNCS.cash_out({ config = {} })
    end

    local num_items = function(area)
      local count = 0
      if area and area.cards then
        for _, v in ipairs(area.cards) do
          if v.children.buy_button and v.children.buy_button.definition then
            count = count + 1
          end
        end
      end
      return count
    end

    -- Wait for SHOP state after state transition completes
    G.E_MANAGER:add_event(Event({
      trigger = "condition",
      blocking = false,
      func = function()
        local done = false
        if G.STATE == G.STATES.SHOP and G.STATE_COMPLETE then
          done = num_items(G.shop_booster) > 0 or num_items(G.shop_jokers) > 0 or num_items(G.shop_vouchers) > 0
          if done then
            sendDebugMessage("Return cash_out() - reached SHOP state", "BB.ENDPOINTS")
            send_response(BB_GAMESTATE.get_gamestate())
            return done
          end
        end
        return done
      end,
    }))
  end,
}
