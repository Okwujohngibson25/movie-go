package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Okwujohngibson25/movie-go/internal/config"
	"github.com/Okwujohngibson25/movie-go/internal/database"
	"github.com/Okwujohngibson25/movie-go/internal/middleware"
	"github.com/Okwujohngibson25/movie-go/internal/movie"
	"github.com/Okwujohngibson25/movie-go/internal/postgres"
	"github.com/Okwujohngibson25/movie-go/internal/screen"
	"github.com/Okwujohngibson25/movie-go/internal/showing"
	"github.com/Okwujohngibson25/movie-go/internal/user"
	"github.com/Okwujohngibson25/movie-go/internal/validation"
	"github.com/go-chi/chi/v5"
)

func main() {
	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	validate := validation.NewValidator()

	ctx := context.Background()
	pool, err := database.ConnectPostgres(ctx, cfg)
	if err != nil {
		log.Fatal(err)
	}

	defer pool.Close()

	userRepo := postgres.NewUserSqlcRepository(pool)
	userService := user.NewUserService(userRepo, cfg)
	userHandler := user.NewUserHandler(userService, validate)
	userService.SeedAdmin(cfg)

	movieRepo := postgres.NewMovieSqlcRepository(pool)
	movieService := movie.NewMovieService(movieRepo)
	movieHandler := movie.NewMovieHandler(movieService, validate)

	screenRepo := postgres.NewScreenSqlcRepository(pool)
	screenService := screen.NewScreenService(screenRepo)
	screenHandler := screen.NewScreenHandler(screenService, validate)

	showingRepo := postgres.NewShowingSqlcRepository(pool)
	showingService := showing.NewShowingService(showingRepo, movieRepo)
	showingHandler := showing.NewShowingHandler(showingService)

	r := chi.NewRouter()
	r.Route("/api/v1", func(r chi.Router) {
		// public routes
		r.Route("/auth", func(r chi.Router) {
			r.Post("/register", userHandler.CreateUser)
			r.Post("/login", userHandler.Login)
		})

		r.Route("/admin", func(r chi.Router) {
			// authenticated routes
			r.Group(func(r chi.Router) {
				r.Use(middleware.RequireAuth(cfg.App.JWTSecret))
				r.Use(middleware.RequireAdmin)
				r.Get("/movies", movieHandler.GetAllMovies)
				r.Get("/movies/{movieID}", movieHandler.GetMovieByID)
				r.Put("/movies/{movieID}", movieHandler.UpdateMovieByID)
				r.Post("/movies", movieHandler.CreateMovie)
				r.Delete("/movies/{movieID}", movieHandler.DeleteMovieByID)

				r.Get("/screens", screenHandler.GetAllScreens)
				r.Get("/screens/{screensID}", screenHandler.GetScreensByID)
				r.Put("/screens/{screensID}", screenHandler.UpdateScreensByID)
				r.Post("/screens", screenHandler.CreateScreen)

				r.Get("/screens/{screensID}/seats", screenHandler.GetSeatsByScreenID)

				r.Get("/showings", showingHandler.GetAllShowings)
				r.Post("/showings", showingHandler.CreateShowing)
			})
		})
	})

	srv := &http.Server{
		Addr:    ":9090",
		Handler: r,
	}

	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGTERM, os.Interrupt)

		<-sig

		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := srv.Shutdown(ctx); err != nil {
			log.Printf("server: shutdown err: %v \n", err)
		}
	}()

	listener, err := net.Listen("tcp", ":8080")
	if err != nil {
		log.Fatalf("failed to start server: %v", err)
	}

	log.Println("Server is running on :8080")

	if err := srv.Serve(listener); err != nil {
		if errors.Is(err, http.ErrServerClosed) {
			log.Printf("The signal arrived and shutdown is starting")
		}
		log.Fatalf("shutting down server: %v \n", err)
	}
}
