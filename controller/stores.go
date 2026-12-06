package controller

import (
	"backend/db"
	"backend/models"
	"backend/requests"
	"backend/services"
	"backend/utils"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func CreateStore(c fiber.Ctx) error {
	var storeReq requests.CreateStoreRequest

	// if err := c.Bind().Body(&store); err != nil {
	// 	return c.Status(400).JSON(fiber.Map{
	// 		"err": "Invalid Request Body",
	// 	})
	// }
	if err := c.Bind().Body(&storeReq); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"err": err.Error(),
		})
	}

	storeReq.Name = strings.TrimSpace(storeReq.Name)
	storeReq.Description = strings.TrimSpace(storeReq.Description)
	storeReq.Number = strings.TrimSpace(storeReq.Number)
	// storeReq.Logo = strings.TrimSpace(storeReq.Logo)
	storeReq.FacebookURL = strings.TrimSpace(storeReq.FacebookURL)
	storeReq.InstaURL = strings.TrimSpace(storeReq.InstaURL)
	storeReq.MapLink = strings.TrimSpace(storeReq.MapLink)

	if storeReq.Name == "" {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
			"success": false,
			"message": "Store name is required",
		})
	}

	if storeReq.Number == "" {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
			"success": false,
			"message": "Store number is required",
		})
	}

	userIDValue := c.Locals("userID")
	userIDString, ok := userIDValue.(string)
	if !ok || userIDString == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "User not found in token",
		})
	}

	userID, err := uuid.Parse(userIDString)
	if err != nil {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{
			"success": false,
			"message": "Invalid user ID",
		})
	}

	var existingStore models.Store

	if db.DB.Where("user_id = ?", userID).First(&existingStore).RowsAffected > 0 {
		return c.Status(409).JSON(fiber.Map{
			"success": false,
			"message": "This user already has a store",
		})
	}

	slug := strings.TrimSpace(storeReq.Slug)
	if slug == "" {
		slug = strings.ToLower(storeReq.Name)
		slug = strings.ReplaceAll(slug, " ", "-")
		var cleaned []rune
		for _, r := range slug {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
				cleaned = append(cleaned, r)
			}
		}
		slug = string(cleaned)
	}

	var slugCheck models.Store
	if db.DB.Where("slug = ?", slug).First(&slugCheck).RowsAffected > 0 {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"success": false,
			"message": "Store URL slug is already in use",
		})
	}

	var nameCheck models.Store
	if db.DB.Where("name = ?", storeReq.Name).First(&nameCheck).RowsAffected > 0 {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"success": false,
			"message": "Store name is already in use",
		})
	}

	storeCreation := models.Store{
		UserID:        userID,
		Name:          storeReq.Name,
		Description:   strings.TrimSpace(storeReq.Description),
		Number:        storeReq.Number,
		Logo:          storeReq.Logo,
		FacebookURL:   strings.TrimSpace(storeReq.FacebookURL),
		InstaURL:      strings.TrimSpace(storeReq.InstaURL),
		MapLink:       strings.TrimSpace(storeReq.MapLink),
		BannerImages:  storeReq.BannerImages,
		Slug:          slug,
		StoreTemplate: "classic",
		UpiId:         storeReq.UpiId,
		UpiName:       storeReq.UpiName,
		CodEnabled:    false,
	}
	if storeReq.CodEnabled != nil {
		storeCreation.CodEnabled = *storeReq.CodEnabled
	}

	tx := db.DB.Begin()

	if err := tx.Create(&storeCreation).Error; err != nil {
		tx.Rollback()
		return c.Status(400).JSON(fiber.Map{
			"err": "Could Not Create Store",
		})
	}

	if strings.TrimSpace(storeReq.Address) != "" {
		addressCreation := models.Address{
			UserID:    userID,
			StoreID:   storeCreation.ID,
			Street:    strings.TrimSpace(storeReq.Address),
			IsDefault: true,
		}
		if err := tx.Create(&addressCreation).Error; err != nil {
			tx.Rollback()
			return c.Status(500).JSON(fiber.Map{
				"success": false,
				"message": "Could not create address for store",
			})
		}
	}

	if err := tx.Model(&models.User{}).
		Where("id = ?", userID).
		Update("role", models.RoleStoreOwner).Error; err != nil {

		tx.Rollback()

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Could not update user role",
		})
	}

	// First month free plan
	var basicPlan models.Plan
	if err := tx.Where("price = ? OR name = ?", 99, "basic").First(&basicPlan).Error; err == nil {
		firstMonthFreeSub := models.Subscription{
			UserID:     userID,
			StoreID:    storeCreation.ID,
			PlanID:     basicPlan.ID,
			Status:     models.SubscriptionActive,
			StartDate:  time.Now(),
			ExpiryDate: time.Now().AddDate(0, 1, 0),
			IsTrial:    true,
		}
		tx.Create(&firstMonthFreeSub)
	}

	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Transaction failed",
		})
	}

	var user models.User
	_ = user // suppress unused warning
	// Generate a new JWT with the updated storeowner role
	token, err := utils.GenerateJWT(userID.String(), models.RoleStoreOwner)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Could not generate token",
		})
	}

	secure := os.Getenv("APP_ENV") == "production"
	sameSite := "Lax"
	if secure {
		sameSite = "None"
	}

	// Replace the old cookie
	c.Cookie(&fiber.Cookie{
		Name:     "access_token",
		Value:    token,
		HTTPOnly: true,
		Secure:   secure,
		SameSite: sameSite,
		Path:     "/",
		MaxAge:   30 * 24 * 60 * 60,
		Expires:  time.Now().Add(30 * 24 * time.Hour),
	})

	populateStorePlan(&storeCreation)

	services.Log(c, services.Activity{
		Action:      services.ActionCreateStore,
		Resource:    services.ResourceStore,
		ResourceID:  &storeCreation.ID,
		Description: "Created store: " + storeCreation.Name + " with URL slug: " + storeCreation.Slug,
		Success:     true,
		Metadata:    fiber.Map{"name": storeCreation.Name, "slug": storeCreation.Slug},
	})

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "Store created successfully",
		"data":    storeCreation,
	})
}

func UpdateStore(c fiber.Ctx) error {
	userIDValue := c.Locals("userID")
	userIDString, ok := userIDValue.(string)
	if !ok || userIDString == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "User not found in token",
		})
	}

	userID, err := uuid.Parse(userIDString)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Invalid user ID in token",
		})
	}

	var store models.Store
	if err := db.DB.Where("user_id = ?", userID).First(&store).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
			"success": false,
			"message": "Store not found for this user",
		})
	}

	var storeReq requests.UpdateStoreRequest
	if err := c.Bind().Body(&storeReq); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Invalid request body",
			"error":   err.Error(),
		})
	}

	slug := strings.TrimSpace(storeReq.Slug)
	if slug != "" && slug != store.Slug {
		var slugCheck models.Store
		if db.DB.Where("slug = ? AND id <> ?", slug, store.ID).First(&slugCheck).RowsAffected > 0 {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"success": false,
				"message": "Store URL slug is already in use by another store",
			})
		}
		store.Slug = slug
	}

	if storeReq.Name != "" && storeReq.Name != store.Name {
		var nameCheck models.Store
		if db.DB.Where("name = ? AND id <> ?", strings.TrimSpace(storeReq.Name), store.ID).First(&nameCheck).RowsAffected > 0 {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"success": false,
				"message": "Store name is already in use by another store",
			})
		}
		store.Name = strings.TrimSpace(storeReq.Name)
	}
	store.Description = strings.TrimSpace(storeReq.Description)
	if storeReq.Number != "" {
		store.Number = strings.TrimSpace(storeReq.Number)
	}
	if storeReq.Logo != nil {
		store.Logo = storeReq.Logo
	}
	store.FacebookURL = strings.TrimSpace(storeReq.FacebookURL)
	store.InstaURL = strings.TrimSpace(storeReq.InstaURL)
	store.MapLink = strings.TrimSpace(storeReq.MapLink)
	if storeReq.BannerImages != nil {
		store.BannerImages = storeReq.BannerImages
	}

	if storeReq.DeliveryCharge != nil {
		store.DeliveryCharge = *storeReq.DeliveryCharge
	}
	if storeReq.FreeDeliveryEnabled != nil {
		store.FreeDeliveryEnabled = *storeReq.FreeDeliveryEnabled
	}
	if storeReq.FreeDeliveryThreshold != nil {
		store.FreeDeliveryThreshold = *storeReq.FreeDeliveryThreshold
	}
	if storeReq.CodEnabled != nil {
		store.CodEnabled = *storeReq.CodEnabled
	}

	store.UpiId = strings.TrimSpace(storeReq.UpiId)
	store.UpiName = strings.TrimSpace(storeReq.UpiName)
	store.PrivacyPolicy = strings.TrimSpace(storeReq.PrivacyPolicy)
	store.TermsConditions = strings.TrimSpace(storeReq.TermsConditions)
	if storeReq.StoreTemplate != "" {
		store.StoreTemplate = storeReq.StoreTemplate
	}
	if storeReq.ThemeColor != nil {
		trimmed := strings.TrimSpace(*storeReq.ThemeColor)
		if trimmed != "" {
			store.ThemeColor = trimmed
		} else {
			store.ThemeColor = "#422ad5"
		}
	}
	if storeReq.ThemeAccent != nil {
		store.ThemeAccent = strings.TrimSpace(*storeReq.ThemeAccent)
	}
	if storeReq.ThemeSurface != nil {
		store.ThemeSurface = strings.TrimSpace(*storeReq.ThemeSurface)
	}

	if err := db.DB.Save(&store).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Could not update store",
			"error":   err.Error(),
		})
	}

	populateStorePlan(&store)
	populateStoreOwner(&store)

	services.Log(c, services.Activity{
		Action:      services.ActionUpdateStore,
		Resource:    services.ResourceStore,
		ResourceID:  &store.ID,
		Description: "Updated store: " + store.Name,
		Success:     true,
		Metadata:    fiber.Map{"name": store.Name, "slug": store.Slug},
	})

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Store updated successfully",
		"data":    store,
	})
}

func GetStoreBySlug(c fiber.Ctx) error {
	slug := c.Params("slug")
	if slug == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Slug parameter is required",
		})
	}

	var store models.Store
	err := db.DB.
		Preload("Address").
		Preload("SEO").
		Preload("Products").
		Where("slug = ?", slug).
		First(&store).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"success": false,
				"message": "Store not found",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Could not query store",
			"error":   err.Error(),
		})
	}

	if store.IsSuspended {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"success": false,
			"message": "This store has been temporarily suspended by the administrator",
		})
	}

	populateStorePlan(&store)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Store fetched successfully",
		"data":    store,
	})
}

func GetAllStores(c fiber.Ctx) error {
	var stores []models.Store

	if err := db.DB.
		Preload("Address").
		Preload("SEO").
		Preload("Products").
		Find(&stores).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Could not fetch stores",
		})
	}

	for i := range stores {
		populateStorePlan(&stores[i])
	}
	populateStoreOwners(stores)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Stores fetched successfully",
		"count":   len(stores),
		"data":    stores,
	})
}

func GetMyStore(c fiber.Ctx) error {
	userIDValue := c.Locals("userID")
	userIDString, ok := userIDValue.(string)
	if !ok || userIDString == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "User Not Found In Token",
		})
	}
	userID, err := uuid.Parse(userIDString)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Invalid user ID in token",
		})
	}

	var store models.Store

	err = db.DB.Preload("Address").Preload("SEO").Preload("Products").Where("user_id = ?", userID).First(&store).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Store not found for this user",
			})
		}

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Could not get store",
			"error":   err.Error(),
		})
	}

	populateStorePlan(&store)

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Store fetched successfully",
		"data":    store,
	})
}

type AdminUpdateStoreInput struct {
	Name              string  `json:"storeName"`
	Slug              string  `json:"slug"`
	Number            string  `json:"number"`
	Description       string  `json:"description"`
	FacebookURL       *string `json:"facebookurl"`
	InstaURL          *string `json:"instaurl"`
	MapLink           *string `json:"maplink"`
	UpiId             *string `json:"upiId"`
	UpiName           *string `json:"upiName"`
	StoreTemplate     string  `json:"storeTemplate"`
	PlanName          string  `json:"planName"`
	IsSuspended       *bool   `json:"isSuspended"`
	PauseSubscription *bool   `json:"pauseSubscription"`
	ExtraOrderLimit   *int    `json:"extraOrderLimit"`
}

func AdminUpdateStore(c fiber.Ctx) error {
	id := c.Params("id")
	storeUUID, err := uuid.Parse(id)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid store ID format"})
	}

	input := new(AdminUpdateStoreInput)
	if err := c.Bind().Body(input); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid request body"})
	}

	input.Name = strings.TrimSpace(input.Name)
	input.Slug = strings.TrimSpace(input.Slug)
	input.Number = strings.TrimSpace(input.Number)
	input.Description = strings.TrimSpace(input.Description)
	input.StoreTemplate = strings.TrimSpace(input.StoreTemplate)
	input.PlanName = strings.ToLower(strings.TrimSpace(input.PlanName))

	if input.Name == "" || input.Slug == "" {
		return c.Status(fiber.StatusUnprocessableEntity).JSON(fiber.Map{"success": false, "message": "Store name and Slug are required"})
	}

	var store models.Store
	if err := db.DB.First(&store, "id = ?", storeUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": "Store not found"})
	}

	// Check slug conflict
	var slugCheck models.Store
	if db.DB.Where("slug = ? AND id <> ?", input.Slug, store.ID).First(&slugCheck).RowsAffected > 0 {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"success": false, "message": "Slug is already in use"})
	}

	tx := db.DB.Begin()

	store.Name = input.Name
	store.Slug = input.Slug
	store.Number = input.Number
	store.Description = input.Description
	if input.FacebookURL != nil {
		store.FacebookURL = strings.TrimSpace(*input.FacebookURL)
	}
	if input.InstaURL != nil {
		store.InstaURL = strings.TrimSpace(*input.InstaURL)
	}
	if input.MapLink != nil {
		store.MapLink = strings.TrimSpace(*input.MapLink)
	}
	if input.UpiId != nil {
		store.UpiId = strings.TrimSpace(*input.UpiId)
	}
	if input.UpiName != nil {
		store.UpiName = strings.TrimSpace(*input.UpiName)
	}
	store.StoreTemplate = input.StoreTemplate
	if input.IsSuspended != nil {
		store.IsSuspended = *input.IsSuspended
	}
	if input.ExtraOrderLimit != nil {
		store.ExtraOrderLimit = *input.ExtraOrderLimit
	}

	if err := tx.Save(&store).Error; err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to update store details"})
	}

	// Update Plan if provided
	if input.PlanName != "" {
		var plan models.Plan
		if err := tx.Where("name = ?", input.PlanName).First(&plan).Error; err == nil {
			var sub models.Subscription
			errSub := tx.Where("store_id = ?", store.ID).First(&sub).Error
			if errSub != nil {
				if errors.Is(errSub, gorm.ErrRecordNotFound) {
					sub = models.Subscription{
						UserID:     store.UserID,
						StoreID:    store.ID,
						PlanID:     plan.ID,
						Status:     models.SubscriptionActive,
						StartDate:  time.Now(),
						ExpiryDate: time.Now().AddDate(0, 0, plan.DurationDay),
					}
					tx.Create(&sub)
				}
			} else {
				sub.PlanID = plan.ID
				sub.Status = models.SubscriptionActive
				sub.StartDate = time.Now()
				sub.ExpiryDate = time.Now().AddDate(0, 0, plan.DurationDay)
				tx.Save(&sub)
			}
		}
	}

	// Process pauseSubscription toggle
	if input.PauseSubscription != nil {
		var sub models.Subscription
		if errSub := tx.Where("store_id = ?", store.ID).Order("created_at desc").First(&sub).Error; errSub == nil {
			if *input.PauseSubscription {
				sub.Status = models.SubscriptionSuspended
			} else {
				sub.Status = "active"
			}
			tx.Save(&sub)
		}
	}

	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Failed to commit store update"})
	}

	populateStorePlan(&store)
	populateStoreOwner(&store)

	services.Log(c, services.Activity{
		Action:      services.ActionUpdateStore,
		Resource:    services.ResourceStore,
		ResourceID:  &store.ID,
		Description: "Admin updated store profile for " + store.Name + " (Plan: " + store.Plan + ")",
		Success:     true,
		Metadata:    fiber.Map{"name": store.Name, "slug": store.Slug, "plan": store.Plan},
	})

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Store updated successfully",
		"data":    store,
	})
}

func deleteStoreCascade(tx *gorm.DB, storeID uuid.UUID) error {
	if err := tx.Where("store_id = ?", storeID).Delete(&models.Product{}).Error; err != nil {
		return err
	}
	if err := tx.Where("store_id = ?", storeID).Delete(&models.Category{}).Error; err != nil {
		return err
	}
	if err := tx.Where("store_id = ?", storeID).Delete(&models.Orders{}).Error; err != nil {
		return err
	}
	if err := tx.Where("store_id = ?", storeID).Delete(&models.SubscriptionUsage{}).Error; err != nil {
		return err
	}
	if err := tx.Where("store_id = ?", storeID).Delete(&models.Subscription{}).Error; err != nil {
		return err
	}
	if err := tx.Where("store_id = ?", storeID).Delete(&models.Address{}).Error; err != nil {
		return err
	}
	if err := tx.Where("store_id = ?", storeID).Delete(&models.SEO{}).Error; err != nil {
		return err
	}
	return tx.Where("id = ?", storeID).Delete(&models.Store{}).Error
}

func AdminDeleteStore(c fiber.Ctx) error {
	id := c.Params("id")
	storeUUID, err := uuid.Parse(id)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": "Invalid store ID format"})
	}

	var store models.Store
	if err := db.DB.First(&store, "id = ?", storeUUID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"success": false, "message": "Store not found"})
	}

	tx := db.DB.Begin()
	if err := deleteStoreCascade(tx, store.ID); err != nil {
		tx.Rollback()
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Could not delete store"})
	}

	if err := tx.Commit().Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"success": false, "message": "Could not delete store"})
	}

	services.Log(c, services.Activity{
		Action:      services.ActionDeleteStore,
		Resource:    services.ResourceStore,
		ResourceID:  &store.ID,
		Description: "Admin deleted store " + store.Name,
		Success:     true,
		Metadata:    fiber.Map{"name": store.Name, "slug": store.Slug},
	})

	return c.JSON(fiber.Map{
		"success": true,
		"message": "Store deleted successfully",
	})
}

func populateStorePlan(store *models.Store) {
	var sub models.Subscription
	err := db.DB.Preload("Plan").
		Joins("JOIN plans ON plans.id = subscriptions.plan_id").
		Where("subscriptions.store_id = ? AND LOWER(plans.name) NOT LIKE ? AND LOWER(plans.name) NOT LIKE ?", store.ID, "%addon%", "%add-on%").
		Order("subscriptions.created_at desc").
		First(&sub).Error
	if err == nil && sub.Status == "active" && time.Now().Before(sub.ExpiryDate) {
		store.SubscriptionStatus = sub.Status
		store.SubscriptionExpiry = sub.ExpiryDate.Format(time.RFC3339)
		store.Plan = sub.Plan.Name
		store.PlanFeatures = sub.Plan.Features
	} else {
		// All functions open for free
		store.SubscriptionStatus = "active"
		store.SubscriptionExpiry = time.Now().AddDate(10, 0, 0).Format(time.RFC3339)
		store.Plan = "growth"
	}
}

func populateStoreOwner(store *models.Store) {
	if store == nil {
		return
	}
	var user models.User
	if err := db.DB.Select("id, name, email").First(&user, "id = ?", store.UserID).Error; err == nil {
		store.OwnerName = user.Name
		store.OwnerEmail = user.Email
	}
}

func populateStoreOwners(stores []models.Store) {
	if len(stores) == 0 {
		return
	}
	userIDSet := make(map[uuid.UUID]struct{}, len(stores))
	userIDs := make([]uuid.UUID, 0, len(stores))
	for _, s := range stores {
		if _, exists := userIDSet[s.UserID]; !exists {
			userIDSet[s.UserID] = struct{}{}
			userIDs = append(userIDs, s.UserID)
		}
	}
	var users []models.User
	if err := db.DB.Select("id, name, email").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		return
	}
	userMap := make(map[uuid.UUID]models.User, len(users))
	for _, u := range users {
		userMap[u.ID] = u
	}
	for i := range stores {
		if u, ok := userMap[stores[i].UserID]; ok {
			stores[i].OwnerName = u.Name
			stores[i].OwnerEmail = u.Email
		}
	}
}
